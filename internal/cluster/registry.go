// Package cluster 基于 Redis 的集群节点注册、心跳与呼叫亲和性绑定。
package cluster

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/open-switch/open-switch/internal/config"
	"github.com/redis/go-redis/v9"
)

const keyPrefix = "openswitch:"

// NodeInfo 描述集群中的一个节点成员及其负载状态。
type NodeInfo struct {
	NodeID      string    `json:"node_id"`
	HTTPAddr    string    `json:"http_addr"`
	SIPAddr     string    `json:"sip_addr"`
	ActiveCalls int       `json:"active_calls"`
	Draining    bool      `json:"draining"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Registry 通过 Redis 维护节点心跳与呼叫到节点的亲和绑定。
type Registry struct {
	cfg    config.ClusterConfig
	nodeID string
	redis  config.RedisConfig
	httpAd string
	sipAd  string
	logger *slog.Logger

	client *redis.Client

	draining   atomic.Bool
	localCalls atomic.Int64

	mu sync.Mutex
}

// New 构造注册表；未启用集群或无 Redis 地址时 client 为 nil 仍可安全使用。
func New(cfg *config.Config, logger *slog.Logger) (*Registry, error) {
	r := &Registry{
		cfg:    cfg.Cluster,
		nodeID: cfg.NodeID,
		redis:  cfg.Redis,
		httpAd: cfg.Cluster.AdvertiseHTTP,
		sipAd:  cfg.Cluster.AdvertiseSIP,
		logger: logger,
	}
	if !cfg.Cluster.Enabled || cfg.Redis.Addr == "" {
		return r, nil
	}
	r.client = redis.NewClient(&redis.Options{
		Addr:     cfg.Redis.Addr,
		Password: cfg.Redis.Password,
		DB:       cfg.Redis.DB,
	})
	if err := r.client.Ping(context.Background()).Err(); err != nil {
		return nil, fmt.Errorf("redis ping: %w", err)
	}
	logger.Info("cluster redis connected", "addr", cfg.Redis.Addr)
	return r, nil
}

// Enabled 是否已连接 Redis 且集群功能已开启。
func (r *Registry) Enabled() bool {
	return r != nil && r.client != nil && r.cfg.Enabled
}

// Start 在 ctx 存活期间周期性心跳；取消时从 Redis 注销本节点。
func (r *Registry) Start(ctx context.Context) {
	if !r.Enabled() {
		return
	}
	ticker := time.NewTicker(r.cfg.HeartbeatInterval)
	defer ticker.Stop()
	r.heartbeat(ctx)
	for {
		select {
		case <-ctx.Done():
			// 关停时用独立 context，避免父 ctx 已取消导致注销失败
			_ = r.unregisterNode(context.Background())
			return
		case <-ticker.C:
			r.heartbeat(ctx)
		}
	}
}

// heartbeat 将本节点信息写入 Redis 并加入节点集合。
func (r *Registry) heartbeat(ctx context.Context) {
	info := NodeInfo{
		NodeID:      r.nodeID,
		HTTPAddr:    r.httpAd,
		SIPAddr:     r.sipAd,
		ActiveCalls: int(r.localCalls.Load()),
		Draining:    r.draining.Load(),
		UpdatedAt:   time.Now().UTC(),
	}
	b, _ := json.Marshal(info)
	key := keyPrefix + "node:" + r.nodeID
	if err := r.client.Set(ctx, key, b, r.cfg.NodeTTL).Err(); err != nil {
		r.logger.Warn("cluster heartbeat failed", "error", err)
		return
	}
	_ = r.client.SAdd(ctx, keyPrefix+"nodes", r.nodeID).Err()
}

// unregisterNode 删除本节点键并从集群集合移除。
func (r *Registry) unregisterNode(ctx context.Context) error {
	if !r.Enabled() {
		return nil
	}
	key := keyPrefix + "node:" + r.nodeID
	_ = r.client.Del(ctx, key).Err()
	_ = r.client.SRem(ctx, keyPrefix+"nodes", r.nodeID).Err()
	return nil
}

// RegisterCall 将呼叫 ID 绑定到本节点（会话亲和）；SetNX 失败且属主非本节点则报错。
func (r *Registry) RegisterCall(ctx context.Context, callID string) error {
	if !r.Enabled() {
		return nil
	}
	if r.draining.Load() {
		return ErrDraining
	}
	if int(r.localCalls.Load()) >= r.cfg.MaxCallsPerNode {
		return ErrCapacity
	}
	key := keyPrefix + "call:" + callID
	ok, err := r.client.SetNX(ctx, key, r.nodeID, 24*time.Hour).Result()
	if err != nil {
		return err
	}
	if !ok {
		owner, _ := r.client.Get(ctx, key).Result()
		if owner != r.nodeID {
			return fmt.Errorf("%w: owned by %s", ErrWrongNode, owner)
		}
		return nil
	}
	r.localCalls.Add(1)
	return nil
}

// UnregisterCall 解除呼叫绑定并递减本地计数。
func (r *Registry) UnregisterCall(ctx context.Context, callID string) {
	if !r.Enabled() {
		return
	}
	key := keyPrefix + "call:" + callID
	_ = r.client.Del(ctx, key).Err()
	if r.localCalls.Load() > 0 {
		r.localCalls.Add(-1)
	}
}

// OwnerNode 返回拥有该呼叫的节点 ID；未启用集群时返回本节点。
func (r *Registry) OwnerNode(ctx context.Context, callID string) (string, error) {
	if !r.Enabled() {
		return r.nodeID, nil
	}
	key := keyPrefix + "call:" + callID
	return r.client.Get(ctx, key).Result()
}

// SetDraining 设置排空标志并立即刷新心跳。
func (r *Registry) SetDraining(v bool) {
	r.draining.Store(v)
	if r.Enabled() {
		r.heartbeat(context.Background())
	}
}

// IsDraining 本节点是否处于排空状态。
func (r *Registry) IsDraining() bool {
	return r.draining.Load()
}

// LocalNode 返回本节点当前快照（不访问 Redis）。
func (r *Registry) LocalNode() NodeInfo {
	return NodeInfo{
		NodeID:      r.nodeID,
		HTTPAddr:    r.httpAd,
		SIPAddr:     r.sipAd,
		ActiveCalls: int(r.localCalls.Load()),
		Draining:    r.draining.Load(),
		UpdatedAt:   time.Now().UTC(),
	}
}

// ListNodes 列出集群中仍存活的节点（心跳键未过期的成员）。
func (r *Registry) ListNodes(ctx context.Context) ([]NodeInfo, error) {
	if !r.Enabled() {
		return []NodeInfo{r.LocalNode()}, nil
	}
	ids, err := r.client.SMembers(ctx, keyPrefix+"nodes").Result()
	if err != nil {
		return nil, err
	}
	var out []NodeInfo
	for _, id := range ids {
		b, err := r.client.Get(ctx, keyPrefix+"node:"+id).Bytes()
		if err != nil {
			continue
		}
		var n NodeInfo
		if json.Unmarshal(b, &n) == nil {
			out = append(out, n)
		}
	}
	return out, nil
}

// PickLeastLoaded 选择未排空且活跃呼叫最少的节点（供未来 SIP 代理路由）。
func (r *Registry) PickLeastLoaded(ctx context.Context) (NodeInfo, error) {
	nodes, err := r.ListNodes(ctx)
	if err != nil {
		return NodeInfo{}, err
	}
	var best *NodeInfo
	for i := range nodes {
		n := nodes[i]
		if n.Draining {
			continue
		}
		if best == nil || n.ActiveCalls < best.ActiveCalls {
			best = &n
		}
	}
	if best == nil {
		return NodeInfo{}, errors.New("no available nodes")
	}
	return *best, nil
}

// Close 关闭 Redis 客户端。
func (r *Registry) Close() error {
	if r.client != nil {
		return r.client.Close()
	}
	return nil
}
