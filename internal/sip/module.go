// Package sip 实现 SIP 信令：分机注册、入局路由、桥接、WebRTC/IVR 转接。
package sip

import (
	"context"
	"fmt"
	"log/slog"
	"sync"

	"github.com/emiago/diago"
	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/open-switch/open-switch/internal/config"
	"github.com/open-switch/open-switch/internal/core"
	"github.com/open-switch/open-switch/internal/dialplan"
	"github.com/open-switch/open-switch/internal/interop"
	"github.com/open-switch/open-switch/internal/ivr"
	"github.com/open-switch/open-switch/internal/recording"
	"github.com/open-switch/open-switch/internal/store"
)

// dialogBinding 将 SIP 对话 ID 映射到核心会话与腿 ID，便于挂断时清理。
type dialogBinding struct {
	sessionID string
	legID     string
}

// Module SIP 模块：信令、注册、拨号计划驱动的入局处理。
type Module struct {
	cfg    config.SIPConfig
	full   *config.Config
	ctrl   *core.CallController
	logger *slog.Logger

	ua        *sipgo.UserAgent
	dg        *diago.Diago
	registrar *Registrar

	externalHost string // 写入 Contact/Via 的对外信令地址
	bindPort     int

	dialogs sync.Map // dialog ID -> 会话/腿绑定

	webrtc    interop.WebRTCInbound
	dialplan  *dialplan.Engine
	recording *recording.Tap
	admin     *store.Store
	ivr       *ivr.Runner
}

// NewModule 构造 SIP 模块；admin 非空时启用数据库分机认证、拨号计划与 IVR。
func NewModule(full *config.Config, ctrl *core.CallController, webrtc interop.WebRTCInbound, dp *dialplan.Engine, rec *recording.Tap, admin *store.Store, logger *slog.Logger) *Module {
	host, port, _ := full.SIP.BindAddr()
	ext := full.SIP.ExternalIP
	if ext == "" {
		ext = host
		if ext == "0.0.0.0" || ext == "" {
			ext = "127.0.0.1"
		}
	}
	m := &Module{
		cfg:          full.SIP,
		full:         full,
		ctrl:         ctrl,
		logger:       logger,
		externalHost: ext,
		bindPort:     port,
		webrtc:       webrtc,
		dialplan:     dp,
		recording:    rec,
		admin:        admin,
	}
	if admin != nil {
		m.ivr = ivr.NewRunner(admin, logger, m.bridgeFromIVR)
	}
	return m
}

// ApplySettings 从管理库刷新对外 SIP 信令地址（external_ip）。
func (m *Module) ApplySettings() {
	if m.admin == nil {
		return
	}
	if ip := m.admin.Snapshot().Setting(store.SettingSIPExternalIP, ""); ip != "" {
		m.externalHost = ip
	}
}

// SetWebRTC 注入 WebRTC 入局处理器（与 Gateway.AttachSIPInbound 对接）。
func (m *Module) SetWebRTC(w interop.WebRTCInbound) {
	m.webrtc = w
}

// Invite 向已注册分机或交换机地址发起 SIP 外呼（interop.SIPDialer 实现）。
func (m *Module) Invite(ctx context.Context, to string, opts diago.InviteOptions) (*diago.DialogClientSession, error) {
	return m.dg.Invite(ctx, m.resolveRecipient(to), opts)
}

// Setup 初始化 UA、REGISTER 处理器、diago 传输与编解码配置。
func (m *Module) Setup() error {
	ua, err := sipgo.NewUA(
		sipgo.WithUserAgent("open-switch"),
		sipgo.WithUserAgentHostname(m.externalHost),
	)
	if err != nil {
		return fmt.Errorf("sip ua: %w", err)
	}
	m.ua = ua

	srv, err := sipgo.NewServer(ua)
	if err != nil {
		return fmt.Errorf("sip server: %w", err)
	}

	var auth AuthProvider = mapAuth(m.cfg.Users)
	if m.admin != nil {
		auth = MultiAuth(m.admin.Auth(), mapAuth(m.cfg.Users))
	}
	m.registrar = NewRegistrar(m.cfg.Realm, auth, m.logger)
	m.ApplySettings()
	m.registrar.Attach(srv)

	opts, err := buildDiagoOptions(m.full, m.externalHost)
	if err != nil {
		return err
	}
	opts = append(opts, diago.WithServer(srv), diago.WithLogger(m.logger))

	m.dg = diago.NewDiago(ua, opts...)

	m.logger.Info("sip ready",
		"listen", m.cfg.Listen,
		"transport", m.cfg.Transport,
		"srtp", m.cfg.SRTPMode,
		"tls", m.cfg.TLSEnabled,
		"extensions_db", m.admin != nil,
	)
	return nil
}

// ReloadAdmin 热加载管理库中的分机、拨号计划与 external_ip。
func (m *Module) ReloadAdmin() {
	if m.admin == nil {
		return
	}
	_ = m.admin.Reload(context.Background())
	m.ApplySettings()
	if m.dialplan != nil {
		m.dialplan.Reload(m.admin.Snapshot().Dialplan)
	}
}

// Start 启动 diago 入局 INVITE 服务（内部调用 Setup 若尚未初始化）。
func (m *Module) Start(ctx context.Context) error {
	if m.dg == nil {
		if err := m.Setup(); err != nil {
			return err
		}
	}
	handler := &callHandler{mod: m}
	return m.dg.Serve(ctx, handler.serve)
}

// resolveRecipient 将分机号解析为 INVITE 目标 URI；无注册时回退到交换机对外地址。
func (m *Module) resolveRecipient(toUser string) sip.Uri {
	if uri, ok := m.registrar.Lookup(toUser); ok {
		if uri.Host != "" && uri.Port > 0 {
			return uri
		}
		m.logger.Warn("registration has invalid contact", "user", toUser, "contact", uri.String())
	}
	port := m.bindPort
	if port == 0 {
		port = 5060
	}
	return sip.Uri{
		User: toUser,
		Host: m.externalHost,
		Port: port,
	}
}

// SIPRegistrations 返回当前 REGISTER 绑定（运维/调试）。
func (m *Module) SIPRegistrations() map[string]string {
	if m.registrar == nil {
		return nil
	}
	return m.registrar.ListBindings()
}

// trackDialog 记录 SIP 对话与核心会话/腿的对应关系。
func (m *Module) trackDialog(dialogID, sessionID, legID string) {
	m.dialogs.Store(dialogID, dialogBinding{sessionID: sessionID, legID: legID})
}

// cleanupCall 挂断 SIP 对话并从控制器移除会话（双向桥接结束时的统一清理）。
func (m *Module) cleanupCall(sessionID string, in *diago.DialogServerSession, out *diago.DialogClientSession, cause string) {
	if in != nil {
		_ = in.Hangup(in.Context())
		m.dialogs.Delete(in.ID)
	}
	if out != nil {
		_ = out.Hangup(out.Context())
		m.dialogs.Delete(out.ID)
	}
	_ = m.ctrl.Hangup(sessionID, cause)
}

// Diago 暴露底层 diago 实例，供后续外呼 API 等扩展使用。
func (m *Module) Diago() *diago.Diago {
	return m.dg
}
