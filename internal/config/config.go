// Package config 从 YAML 加载应用配置、填充默认值并提供 SIP 辅助解析。
package config

import (
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Config 为 open-switch 进程的顶层配置。
type Config struct {
	NodeID string `yaml:"node_id"`

	HTTP    HTTPConfig    `yaml:"http"`
	SIP     SIPConfig     `yaml:"sip"`
	WebRTC  WebRTCConfig  `yaml:"webrtc"`
	Cluster ClusterConfig `yaml:"cluster"`

	Dialplan  DialplanConfig  `yaml:"dialplan"`
	CDR       CDRConfig       `yaml:"cdr"`
	Recording RecordingConfig `yaml:"recording"`
	RateLimit RateLimitConfig `yaml:"rate_limit"`

	Shutdown ShutdownConfig `yaml:"shutdown"`
	Codecs   []string       `yaml:"codecs"`
	Video    VideoConfig    `yaml:"video"`

	Redis RedisConfig `yaml:"redis"`
	DB    DBConfig    `yaml:"database"`
	Admin AdminConfig `yaml:"admin"`
}

// HTTPConfig HTTP 服务监听地址。
type HTTPConfig struct {
	Listen string `yaml:"listen"`
}

// SIPConfig SIP 栈、TLS、SRTP 与 Digest 用户配置。
type SIPConfig struct {
	Listen     string            `yaml:"listen"`
	Transport  string            `yaml:"transport"`
	ExternalIP string            `yaml:"external_ip"`
	Realm      string            `yaml:"realm"`
	Users      map[string]string `yaml:"users"`

	TLSEnabled bool   `yaml:"tls_enabled"`
	CertFile   string `yaml:"cert_file"`
	KeyFile    string `yaml:"key_file"`
	SRTPMode   string `yaml:"srtp_mode"`
}

// WebRTCConfig 浏览器 WebRTC 网关相关选项。
type WebRTCConfig struct {
	Enabled   bool     `yaml:"enabled"`
	STUNURLs  []string `yaml:"stun_urls"`
	WaitAlias string   `yaml:"wait_alias"` // 拨号计划中 WebRTC 目标前缀
}

// VideoConfig 是否启用视频编解码路径。
type VideoConfig struct {
	Enabled bool `yaml:"enabled"`
}

// ClusterConfig 多节点 Redis 注册与容量限制。
type ClusterConfig struct {
	Enabled           bool          `yaml:"enabled"`
	HeartbeatInterval time.Duration `yaml:"heartbeat_interval"`
	NodeTTL           time.Duration `yaml:"node_ttl"`
	MaxCallsPerNode   int           `yaml:"max_calls_per_node"`
	AdvertiseHTTP     string        `yaml:"advertise_http"`
	AdvertiseSIP      string        `yaml:"advertise_sip"`
}

// DialplanConfig 静态拨号计划文件路径。
type DialplanConfig struct {
	File string `yaml:"file"`
}

// CDRConfig 话单写入数据库或回退文件。
type CDRConfig struct {
	Enabled      bool   `yaml:"enabled"`
	DSN          string `yaml:"dsn"`
	FallbackFile string `yaml:"fallback_file"`
}

// RecordingConfig 录音落盘目录。
type RecordingConfig struct {
	Enabled bool   `yaml:"enabled"`
	Dir     string `yaml:"dir"`
}

// RateLimitConfig API/并发层面的限流参数。
type RateLimitConfig struct {
	MaxConcurrent int     `yaml:"max_concurrent"`
	MaxCPS        float64 `yaml:"max_cps"`
}

// ShutdownConfig 优雅关停时等待会话排空的最长时间。
type ShutdownConfig struct {
	DrainTimeout time.Duration `yaml:"drain_timeout"`
}

// RedisConfig 集群注册表使用的 Redis 连接。
type RedisConfig struct {
	Addr     string `yaml:"addr"`
	Password string `yaml:"password"`
	DB       int    `yaml:"db"`
}

// DBConfig 管理库与 CDR 共用的数据库 DSN。
type DBConfig struct {
	DSN string `yaml:"dsn"`
}

// AdminConfig 管理 API 鉴权令牌。
type AdminConfig struct {
	Token string `yaml:"token"`
}

// Load 从 path 读取 YAML 并应用默认值。
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read config: %w", err)
	}
	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("parse config: %w", err)
	}
	cfg.applyDefaults()
	return &cfg, nil
}

// applyDefaults 为未配置字段填充合理缺省值。
func (c *Config) applyDefaults() {
	if c.NodeID == "" {
		c.NodeID = "node-1"
	}
	if c.HTTP.Listen == "" {
		c.HTTP.Listen = ":8080"
	}
	if c.SIP.Listen == "" {
		c.SIP.Listen = ":5060"
	}
	if c.SIP.Transport == "" {
		c.SIP.Transport = "udp"
	}
	if c.SIP.Realm == "" {
		c.SIP.Realm = "open-switch"
	}
	if c.SIP.SRTPMode == "" {
		c.SIP.SRTPMode = "none"
	}
	if c.WebRTC.WaitAlias == "" {
		c.WebRTC.WaitAlias = "webrtc:"
	}
	if len(c.WebRTC.STUNURLs) == 0 {
		c.WebRTC.STUNURLs = []string{"stun:stun.l.google.com:19302"}
	}
	if c.Dialplan.File == "" {
		c.Dialplan.File = "configs/dialplan.yaml"
	}
	if c.CDR.FallbackFile == "" {
		c.CDR.FallbackFile = "data/cdr.jsonl"
	}
	if c.Recording.Dir == "" {
		c.Recording.Dir = "data/recordings"
	}
	if c.RateLimit.MaxConcurrent == 0 {
		c.RateLimit.MaxConcurrent = 500
	}
	if c.RateLimit.MaxCPS == 0 {
		c.RateLimit.MaxCPS = 50
	}
	if c.Shutdown.DrainTimeout == 0 {
		c.Shutdown.DrainTimeout = 30 * time.Second
	}
	if len(c.Codecs) == 0 {
		c.Codecs = []string{"PCMU", "PCMA"}
	}
	if c.Cluster.HeartbeatInterval == 0 {
		c.Cluster.HeartbeatInterval = 10 * time.Second
	}
	if c.Cluster.NodeTTL == 0 {
		c.Cluster.NodeTTL = 30 * time.Second
	}
	if c.Cluster.MaxCallsPerNode == 0 {
		c.Cluster.MaxCallsPerNode = 500
	}
	if c.Cluster.AdvertiseHTTP == "" {
		c.Cluster.AdvertiseHTTP = c.HTTP.Listen
	}
	if c.Cluster.AdvertiseSIP == "" {
		c.Cluster.AdvertiseSIP = c.SIP.Listen
	}
	if c.DB.DSN == "" && c.CDR.DSN != "" {
		c.DB.DSN = c.CDR.DSN
	}
}

// BindAddr 解析 SIP listen 为 host 与端口；":5060" 形式补全为 0.0.0.0。
func (s SIPConfig) BindAddr() (host string, port int, err error) {
	listen := s.Listen
	if strings.HasPrefix(listen, ":") {
		listen = "0.0.0.0" + listen
	}
	if !strings.Contains(listen, ":") {
		return listen, 5060, nil
	}
	host, p, err := net.SplitHostPort(listen)
	if err != nil {
		return "", 0, err
	}
	if host == "" {
		host = "0.0.0.0"
	}
	var portNum int
	if _, err = fmt.Sscanf(p, "%d", &portNum); err != nil {
		return "", 0, fmt.Errorf("invalid sip listen port %q: %w", p, err)
	}
	return host, portNum, nil
}

// MediaSRTPLevel 将 srtp_mode 字符串映射为 diago 媒体层 SRTP 级别（0=无，1=SDES，2=DTLS）。
func (s SIPConfig) MediaSRTPLevel() int {
	switch strings.ToLower(s.SRTPMode) {
	case "sdes":
		return 1
	case "dtls":
		return 2
	default:
		return 0
	}
}
