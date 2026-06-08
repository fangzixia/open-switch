// Package webrtc 提供 WebRTC 信令（HTTP API）及与 SIP 腿之间的 RTP 桥接。
package webrtc

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/emiago/diago"
	"github.com/open-switch/open-switch/internal/bridge"
	"github.com/open-switch/open-switch/internal/config"
	"github.com/open-switch/open-switch/internal/core"
	"github.com/open-switch/open-switch/internal/interop"
	"github.com/open-switch/open-switch/internal/testmedia"
	"github.com/pion/rtcp"
	pion "github.com/pion/webrtc/v4"
)

// Gateway WebRTC 网关：维护等待中的浏览器会话，并在需要时与 SIP 侧互通媒体。
type Gateway struct {
	cfg     config.WebRTCConfig
	video   bool // 是否协商 H.264 视频
	ctrl    *core.CallController
	dialer  interop.SIPDialer
	logger  *slog.Logger
	waiting sync.Map // user -> *peerSession，/webrtc/wait 注册，供 SIP 入局消费
	active  sync.Map // call_id -> *peerSession，进行中的通话
}

// NewGateway 构造 WebRTC 网关；dialer 用于浏览器主叫 SIP 外呼。
func NewGateway(cfg *config.Config, ctrl *core.CallController, dialer interop.SIPDialer, logger *slog.Logger) *Gateway {
	return &Gateway{
		cfg:    cfg.WebRTC,
		video:  cfg.Video.Enabled,
		ctrl:   ctrl,
		dialer: dialer,
		logger: logger,
	}
}

// Register 在 HTTP 路由上挂载演示页与 /api/v1/webrtc/* 信令接口；未启用时无操作。
func (g *Gateway) Register(mux *http.ServeMux) {
	if !g.cfg.Enabled {
		return
	}
	mux.HandleFunc("GET /demo/", g.serveDemo)
	mux.HandleFunc("GET /demo", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/demo/", http.StatusMovedPermanently)
	})
	mux.HandleFunc("POST /api/v1/webrtc/wait", g.handleWait)
	mux.HandleFunc("POST /api/v1/webrtc/call", g.handleCall)
}

// Start 在 ctx 取消前保持网关存活（实际信令由 Register 挂到的 HTTP 服务器处理）。
func (g *Gateway) Start(ctx context.Context) error {
	if !g.cfg.Enabled {
		g.logger.Info("webrtc gateway disabled")
		<-ctx.Done()
		return ctx.Err()
	}
	g.logger.Info("webrtc gateway enabled", "stun", g.cfg.STUNURLs, "video", g.video)
	<-ctx.Done()
	return ctx.Err()
}

// WebRTCUserFromSIPTo 从拨号串（如 webrtc:alice）解析 WebRTC 用户名。
func (g *Gateway) WebRTCUserFromSIPTo(to string) (string, bool) {
	prefix := g.cfg.WaitAlias
	if !strings.HasPrefix(to, prefix) {
		return "", false
	}
	user := strings.TrimPrefix(to, prefix)
	if user == "" {
		return "", false
	}
	return user, true
}

// TakeWaiting 取出并删除指定用户的等待会话（SIP 入局时调用，仅一次有效）。
func (g *Gateway) TakeWaiting(user string) (*peerSession, bool) {
	v, ok := g.waiting.LoadAndDelete(user)
	if !ok {
		return nil, false
	}
	return v.(*peerSession), true
}

// handleWait POST /api/v1/webrtc/wait：浏览器注册等待，供后续 SIP 拨 webrtc:user 入局。
func (g *Gateway) handleWait(w http.ResponseWriter, r *http.Request) {
	var req struct {
		User string     `json:"user"`
		SDP  sdpMessage `json:"sdp"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.User == "" {
		http.Error(w, "user required", http.StatusBadRequest)
		return
	}
	answer, callID, err := g.registerWait(r.Context(), req.User, req.SDP)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"call_id": callID, "sdp": answer, "video": g.video})
}

// handleCall POST /api/v1/webrtc/call：浏览器主叫，异步 INVITE SIP 被叫并桥接媒体。
func (g *Gateway) handleCall(w http.ResponseWriter, r *http.Request) {
	var req struct {
		To  string     `json:"to"`
		SDP sdpMessage `json:"sdp"`
	}
	if err := readJSON(r, &req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.To == "" {
		http.Error(w, "to required", http.StatusBadRequest)
		return
	}
	answer, callID, err := g.callSIP(r.Context(), req.To, req.SDP)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]any{"call_id": callID, "sdp": answer, "video": g.video})
}

// registerWait 处理 /webrtc/wait：协商 SDP 并将会话放入 waiting 表。
func (g *Gateway) registerWait(_ context.Context, user string, offer sdpMessage) (sdpMessage, string, error) {
	pt, err := newPeerConnection(g.cfg, g.video)
	if err != nil {
		return sdpMessage{}, "", err
	}

	meta := core.SessionMeta{Caller: user, Callee: g.cfg.WaitAlias + user, HasVideo: g.video}
	sess, err := g.ctrl.CreateSessionMeta(meta)
	if err != nil {
		_ = pt.pc.Close()
		return sdpMessage{}, "", err
	}
	leg, err := g.ctrl.AddLeg(sess.ID, core.LegTypeWebRTC, user)
	if err != nil {
		_ = pt.pc.Close()
		return sdpMessage{}, "", err
	}
	_ = g.ctrl.AnswerLeg(sess.ID, leg.ID)

	legCtx, cancel := context.WithCancel(context.Background())
	ps := &peerSession{
		callID:     sess.ID,
		user:       user,
		legID:      leg.ID,
		pc:         pt.pc,
		audioOut:   pt.audioOut,
		videoOut:   pt.videoOut,
		hasVideo:   g.video,
		cancel:     cancel,
		audioReady: make(chan struct{}),
	}
	ps.bindOnTrack()

	answer, err := negotiate(pt.pc, offer)
	if err != nil {
		_ = pt.pc.Close()
		return sdpMessage{}, "", err
	}
	g.waiting.Store(user, ps)
	g.active.Store(sess.ID, ps)
	go g.waitMedia(legCtx, ps)

	g.logger.Info("webrtc wait registered", "user", user, "call_id", sess.ID)
	return answer, sess.ID, nil
}

// callSIP 处理 /webrtc/call：先应答 WebRTC，再异步向 SIP 分机发起外呼。
func (g *Gateway) callSIP(ctx context.Context, to string, offer sdpMessage) (sdpMessage, string, error) {
	if g.dialer == nil {
		return sdpMessage{}, "", fmt.Errorf("sip dialer not ready")
	}

	pt, err := newPeerConnection(g.cfg, g.video)
	if err != nil {
		return sdpMessage{}, "", err
	}

	meta := core.SessionMeta{Caller: "browser", Callee: to, HasVideo: g.video}
	sess, err := g.ctrl.CreateSessionMeta(meta)
	if err != nil {
		_ = pt.pc.Close()
		return sdpMessage{}, "", err
	}
	rtcLeg, err := g.ctrl.AddLeg(sess.ID, core.LegTypeWebRTC, "browser")
	if err != nil {
		_ = pt.pc.Close()
		return sdpMessage{}, "", err
	}

	legCtx, cancel := context.WithCancel(context.Background())
	ps := &peerSession{
		callID:     sess.ID,
		user:       "browser",
		legID:      rtcLeg.ID,
		pc:         pt.pc,
		audioOut:   pt.audioOut,
		videoOut:   pt.videoOut,
		hasVideo:   g.video,
		cancel:     cancel,
		audioReady: make(chan struct{}),
	}
	ps.bindOnTrack()

	answer, err := negotiate(pt.pc, offer)
	if err != nil {
		_ = pt.pc.Close()
		return sdpMessage{}, "", err
	}
	g.active.Store(sess.ID, ps)

	// 立即返回 SDP，客户端才能 apply answer 并建立 ICE；外呼在后台进行。
	// legCtx 使用 Background，避免 HTTP 请求结束后取消媒体协程。
	go g.connectCallSIP(legCtx, sess.ID, ps, rtcLeg.ID, to)

	return answer, sess.ID, nil
}

// connectCallSIP WebRTC 主叫：等待浏览器上送音频轨后 INVITE SIP 被叫并启动 RTP 代理。
func (g *Gateway) connectCallSIP(ctx context.Context, sessID string, ps *peerSession, rtcLegID, to string) {
	if err := g.waitAudioMedia(context.Background(), ps); err != nil {
		g.logger.Error("webrtc call no media", "error", err, "to", to)
		g.endSession(sessID, ps, "NO_MEDIA")
		return
	}

	inviteCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	out, err := g.dialer.Invite(inviteCtx, to, diago.InviteOptions{})
	if err != nil {
		g.logger.Error("webrtc call invite failed", "error", err, "to", to)
		g.endSession(sessID, ps, "INVITE_FAILED")
		return
	}

	if err := testmedia.WaitReady(out, 5*time.Second); err != nil {
		g.logger.Error("webrtc call sip media not ready", "error", err, "to", to)
		_ = out.Hangup(out.Context())
		g.endSession(sessID, ps, "SIP_MEDIA_NOT_READY")
		return
	}

	sipLeg, err := g.ctrl.AddLeg(sessID, core.LegTypeSIP, to)
	if err != nil {
		_ = out.Hangup(out.Context())
		g.endSession(sessID, ps, err.Error())
		return
	}
	_ = g.ctrl.AnswerLeg(sessID, sipLeg.ID)
	_ = g.ctrl.AnswerLeg(sessID, rtcLegID)
	_ = g.ctrl.Bridge(sessID, rtcLegID, sipLeg.ID)

	proxyCtx, proxyCancel := context.WithCancel(context.Background())
	go func() {
		defer proxyCancel()
		_ = bridge.ProxyWebRTCToSIP(proxyCtx, out, ps.media(), g.logger)
	}()
	if ps.hasVideo {
		go g.requestKeyframeLoop(proxyCtx, ps.pc)
	}

	go func() {
		select {
		case <-out.Context().Done():
		case <-ctx.Done():
		case <-proxyCtx.Done():
		}
		_ = out.Hangup(out.Context())
		g.endSession(sessID, ps, "NORMAL_CLEARING")
	}()
}

// AttachSIPInbound SIP 入局（如 bob 拨 webrtc:alice）：绑定先前 wait 的 WebRTC 会话并桥接 RTP。
func (g *Gateway) AttachSIPInbound(_ context.Context, inDialog *diago.DialogServerSession, user string) error {
	ps, ok := g.TakeWaiting(user)
	if !ok {
		return fmt.Errorf("no webrtc session for user %q", user)
	}
	sessID := ps.callID

	// 勿用 inDialog.Context()：短促的 SIP 呼叫会过早取消媒体等待。
	// 与 SIP 互通仅保证音频；不等待浏览器上送 H.264 再 attach。
	if err := g.waitAudioMedia(context.Background(), ps); err != nil {
		g.endSession(sessID, ps, "NO_WEBRTC_MEDIA")
		return err
	}

	sipLeg, err := g.ctrl.AddLeg(sessID, core.LegTypeSIP, inDialog.FromUser())
	if err != nil {
		g.endSession(sessID, ps, err.Error())
		return err
	}
	_ = g.ctrl.AnswerLeg(sessID, sipLeg.ID)
	_ = g.ctrl.Bridge(sessID, ps.legID, sipLeg.ID)

	if err := testmedia.WaitReady(inDialog, 5*time.Second); err != nil {
		g.endSession(sessID, ps, "SIP_MEDIA_NOT_READY")
		return err
	}

	proxyCtx, proxyCancel := context.WithCancel(context.Background())
	go func() {
		defer proxyCancel()
		_ = bridge.ProxyWebRTCToSIP(proxyCtx, inDialog, ps.media(), g.logger)
	}()
	if ps.hasVideo {
		go g.requestKeyframeLoop(proxyCtx, ps.pc)
	}

	go func() {
		select {
		case <-inDialog.Context().Done():
		case <-proxyCtx.Done():
		}
		g.endSession(sessID, ps, "NORMAL_CLEARING")
	}()
	return nil
}

// waitMedia 带 15s 超时的 wait 注册媒体等待（含视频时等双轨）。
func (g *Gateway) waitMedia(ctx context.Context, ps *peerSession) error {
	wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	return ps.waitMedia(wctx)
}

// waitAudioMedia 仅等待 WebRTC 音频轨就绪（SIP 腿无视频时不阻塞在 H.264）。
func (g *Gateway) waitAudioMedia(ctx context.Context, ps *peerSession) error {
	wctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	select {
	case <-wctx.Done():
		return wctx.Err()
	case <-ps.audioReady:
	}
	return nil
}

// requestKeyframeLoop 周期性发送 RTCP PLI，便于视频解码端获得关键帧。
func (g *Gateway) requestKeyframeLoop(ctx context.Context, pc *pion.PeerConnection) {
	if pc == nil {
		return
	}
	ticker := time.NewTicker(3 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = pc.WriteRTCP([]rtcp.Packet{&rtcp.PictureLossIndication{}})
		}
	}
}

// endSession 关闭 PeerConnection 并从控制器挂断会话。
func (g *Gateway) endSession(callID string, ps *peerSession, cause string) {
	ps.close()
	g.active.Delete(callID)
	g.waiting.Delete(ps.user)
	_ = g.ctrl.Hangup(callID, cause)
}
