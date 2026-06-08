// models.go 定义从数据库加载到内存快照的业务模型类型。
package store

import "github.com/open-switch/open-switch/internal/dialplan"

// 常用系统设置键名。
const (
	SettingSIPExternalIP = "sip.external_ip"
	SettingIVRPromptDir  = "ivr.prompt_dir"
	SettingSIPRealm      = "sip.realm"
	SettingWebRTCSTUN    = "webrtc.stun_urls"
)

// RecommendedSettings 供 CLI 展示推荐配置项及是否支持热重载。
var RecommendedSettings = []struct {
	Key    string
	Desc   string
	Reload bool
}{
	{SettingSIPExternalIP, "SIP/RTP advertised IP (NAT)", true},
	{SettingIVRPromptDir, "IVR WAV files directory", true},
	{SettingSIPRealm, "Digest realm (future hot reload)", true},
	{SettingWebRTCSTUN, "Comma-separated STUN URLs (future hot reload)", true},
}

// Extension SIP 分机账号。
type Extension struct {
	ID          int64
	Username    string
	Password    string
	DisplayName string
	AgentID     *int64
	AgentCode   string
	Enabled     bool
}

// Agent 坐席/班组。
type Agent struct {
	ID      int64
	Code    string
	Name    string
	Enabled bool
}

// DialplanRule 数据库中的拨号计划规则行。
type DialplanRule struct {
	ID              int64
	Priority        int
	MatchTo         string
	MatchToPrefix   string
	MatchFrom       string
	MatchFromPrefix string
	Action          string
	Target          string
	Cause           string
	Enabled         bool
}

// IVRFlow 一条 IVR 流程及其节点图。
type IVRFlow struct {
	ID          int64
	Name        string
	EntryNodeID int64
	Enabled     bool
	Nodes       map[int64]*IVRNode
}

// IVRNode IVR 图中的单个节点。
type IVRNode struct {
	ID           int64
	FlowID       int64
	Type         string
	PromptPath   string
	TimeoutSec   int
	MaxDigits    int
	BridgeTarget string
	GotoNodeID   int64
	HangupCause  string
	Options      []IVRNodeOption
}

// IVRNodeOption 菜单节点上按键到下一节点的映射。
type IVRNodeOption struct {
	Digit      string
	NextNodeID int64
}

// Snapshot 运行时只读配置聚合。
type Snapshot struct {
	Settings   map[string]string
	Extensions map[string]Extension
	Dialplan   []dialplan.Rule
	IVRFlows   map[string]*IVRFlow
}

// Password 按用户名返回 SIP 摘要认证密码（分机须已启用）。
func (s *Snapshot) Password(username string) (string, bool) {
	e, ok := s.Extensions[username]
	if !ok || !e.Enabled {
		return "", false
	}
	return e.Password, true
}

// Setting 读取 KV 设置，空值时返回 fallback。
func (s *Snapshot) Setting(key, fallback string) string {
	if s.Settings == nil {
		return fallback
	}
	if v, ok := s.Settings[key]; ok && v != "" {
		return v
	}
	return fallback
}

// ToDialplanRule 将存储层规则转换为 dialplan 包使用的结构。
func (r DialplanRule) ToDialplanRule() dialplan.Rule {
	return dialplan.Rule{
		Match: dialplan.Match{
			To:         r.MatchTo,
			ToPrefix:   r.MatchToPrefix,
			From:       r.MatchFrom,
			FromPrefix: r.MatchFromPrefix,
		},
		Action: dialplan.Action(r.Action),
		Target: r.Target,
		Cause:  r.Cause,
	}
}
