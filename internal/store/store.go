// Package store 从 PostgreSQL 加载业务配置，并以内存快照供运行时只读访问。
package store

import (
	"context"
	"fmt"
	"sync/atomic"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/open-switch/open-switch/internal/dialplan"
)

// Store 持有连接池与原子更新的配置快照。
type Store struct {
	pool *pgxpool.Pool
	snap atomic.Pointer[Snapshot]
}

// Open 连接数据库、执行迁移并加载初始快照。
func Open(ctx context.Context, dsn string) (*Store, error) {
	if dsn == "" {
		return nil, fmt.Errorf("database.dsn is required for admin store")
	}
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		return nil, err
	}
	if err := pool.Ping(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	if err := Migrate(ctx, pool); err != nil {
		pool.Close()
		return nil, fmt.Errorf("schema migrate: %w", err)
	}
	s := &Store{pool: pool}
	if err := s.Reload(ctx); err != nil {
		pool.Close()
		return nil, err
	}
	return s, nil
}

// Pool 返回底层 pgx 连接池（供 CLI 等直接写库场景使用）。
func (s *Store) Pool() *pgxpool.Pool { return s.pool }

// Close 关闭连接池。
func (s *Store) Close() { s.pool.Close() }

// Snapshot 返回当前内存中的只读配置视图。
func (s *Store) Snapshot() *Snapshot {
	if v := s.snap.Load(); v != nil {
		return v
	}
	return &Snapshot{}
}

// Reload 从数据库重新加载快照并原子替换。
func (s *Store) Reload(ctx context.Context) error {
	snap, err := s.loadSnapshot(ctx)
	if err != nil {
		return err
	}
	s.snap.Store(snap)
	return nil
}

// loadSnapshot 聚合设置、分机、拨号计划与已启用的 IVR 流程。
func (s *Store) loadSnapshot(ctx context.Context) (*Snapshot, error) {
	settings, err := s.listSettingsMap(ctx)
	if err != nil {
		return nil, err
	}
	exts, err := s.listExtensionsMap(ctx)
	if err != nil {
		return nil, err
	}
	rules, err := s.listDialplanRules(ctx)
	if err != nil {
		return nil, err
	}
	dp := make([]dialplan.Rule, 0, len(rules))
	for _, r := range rules {
		if r.Enabled {
			dp = append(dp, r.ToDialplanRule())
		}
	}
	// 无启用规则时回退到内置默认路由。
	if len(dp) == 0 {
		dp = dialplan.DefaultRules()
	}
	flows, err := s.loadAllIVRFlows(ctx)
	if err != nil {
		return nil, err
	}
	return &Snapshot{
		Settings:   settings,
		Extensions: exts,
		Dialplan:   dp,
		IVRFlows:   flows,
	}, nil
}

// GetIVRFlow 从快照按名称查找 IVR 流程。
func (s *Store) GetIVRFlow(name string) (*IVRFlow, bool) {
	f, ok := s.Snapshot().IVRFlows[name]
	return f, ok
}
