// handler.go 处理入局 INVITE：拨号计划、集群亲和、SIP/WebRTC/IVR 桥接与对话生命周期。
package sip

import (
	"context"
	"errors"
	"net"
	"strings"
	"time"

	"github.com/emiago/diago"
	"github.com/emiago/sipgo/sip"
	"github.com/open-switch/open-switch/internal/cluster"
	"github.com/open-switch/open-switch/internal/core"
	"github.com/open-switch/open-switch/internal/dialplan"
)

// openswitchDialHeader 由测试客户端 sipcall 携带，表示真实路由意图（如 webrtc）。
const openswitchDialHeader = "X-Open-Switch-Dial"

// callHandler 入局 INVITE 的分发逻辑，持有 Module 引用。
type callHandler struct {
	mod *Module
}

// serve 处理入局 INVITE：按拨号计划分发到桥接、WebRTC、IVR 或拒接。
func (h *callHandler) serve(inDialog *diago.DialogServerSession) {
	ctx := inDialog.Context()
	from := inDialog.FromUser()
	to := calleeUser(inDialog.InviteRequest)
	// SIP URI 无法可靠承载 "webrtc:alice" 时，用扩展头还原拨号计划匹配串。
	if h := inDialog.InviteRequest.GetHeader(openswitchDialHeader); h != nil && strings.TrimSpace(h.Value()) == "webrtc" && to != "" {
		to = "webrtc:" + to
	}

	route := h.mod.dialplan.Route(dialplan.Context{From: from, To: to})
	h.mod.logger.Info("dialplan route", "from", from, "to", to, "action", route.Action)

	switch route.Action {
	case dialplan.ActionHangup:
		_ = inDialog.Trying()
		cause := route.Cause
		if cause == "" {
			cause = "Forbidden"
		}
		_ = inDialog.Respond(sip.StatusForbidden, cause, nil)
		return
	case dialplan.ActionWebRTC:
		h.serveWebRTCInbound(ctx, inDialog, route.Target)
		return
	case dialplan.ActionIVR:
		h.serveIVR(ctx, inDialog, route.Target)
		return
	default:
		// 桥接规则未填 target 时，默认桥到 Request-URI 用户（如 bob）。
		bridgeTo := route.Target
		if bridgeTo == "" {
			bridgeTo = to
		}
		h.serveSIPBridge(ctx, inDialog, from, bridgeTo)
	}
}

// serveWebRTCInbound 应答 SIP 并挂接到已 wait 的 WebRTC 用户；阻塞至通话结束。
func (h *callHandler) serveWebRTCInbound(ctx context.Context, inDialog *diago.DialogServerSession, user string) {
	if h.mod.webrtc == nil {
		_ = inDialog.Hangup(ctx)
		return
	}
	if err := inDialog.Trying(); err != nil {
		_ = inDialog.Hangup(ctx)
		return
	}
	if err := inDialog.Ringing(); err != nil {
		_ = inDialog.Hangup(ctx)
		return
	}
	if err := inDialog.Answer(); err != nil {
		_ = inDialog.Hangup(ctx)
		return
	}
	if err := h.mod.webrtc.AttachSIPInbound(ctx, inDialog, user); err != nil {
		h.mod.logger.Error("webrtc attach failed", "error", err, "user", user)
		_ = inDialog.Hangup(ctx)
		return
	}
	select {
	case <-ctx.Done():
	case <-inDialog.Context().Done():
	}
}

// serveSIPBridge 经典两方 SIP 桥：入局腿应答后 InviteBridge 到已注册分机。
func (h *callHandler) serveSIPBridge(ctx context.Context, inDialog *diago.DialogServerSession, from, to string) {
	meta := core.SessionMeta{Caller: from, Callee: to}
	sess, err := h.mod.ctrl.CreateSessionMeta(meta)
	if err != nil {
		h.rejectNewCall(inDialog, err)
		return
	}
	inLeg, err := h.mod.ctrl.AddLeg(sess.ID, core.LegTypeSIP, from)
	if err != nil {
		h.mod.logger.Error("add inbound leg", "error", err)
		_ = inDialog.Hangup(ctx)
		return
	}
	h.mod.trackDialog(inDialog.ID, sess.ID, inLeg.ID)

	if err := inDialog.Trying(); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, "TRYING_FAILED")
		return
	}
	if err := inDialog.Ringing(); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, "RINGING_FAILED")
		return
	}

	recipient := h.mod.resolveRecipient(to)
	h.mod.logger.Info("incoming call", "call_id", sess.ID, "from", from, "to", to, "route", recipient.String())

	bridge := diago.NewBridge()
	if err := inDialog.Answer(); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, "ANSWER_FAILED")
		return
	}
	if err := h.mod.ctrl.AnswerLeg(sess.ID, inLeg.ID); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, err.Error())
		return
	}
	if err := bridge.AddDialogSession(inDialog); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, err.Error())
		return
	}

	if h.mod.recording != nil {
		if f, err := h.mod.recording.Open(sess.ID); err == nil {
			defer f.Close()
		}
	}

	inviteCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	outDialog, err := h.mod.dg.InviteBridge(inviteCtx, recipient, &bridge, diago.InviteOptions{})
	if err != nil {
		h.mod.logger.Error("invite bridge failed", "error", err, "to", recipient.String())
		h.mod.cleanupCall(sess.ID, inDialog, nil, "BRIDGE_FAILED")
		return
	}

	outLeg, err := h.mod.ctrl.AddLeg(sess.ID, core.LegTypeSIP, to)
	if err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, outDialog, err.Error())
		return
	}
	h.mod.trackDialog(outDialog.ID, sess.ID, outLeg.ID)

	if err := h.mod.ctrl.AnswerLeg(sess.ID, outLeg.ID); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, outDialog, err.Error())
		return
	}
	if err := h.mod.ctrl.Bridge(sess.ID, inLeg.ID, outLeg.ID); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, outDialog, err.Error())
		return
	}

	outCtx := outDialog.Context()
	defer h.mod.cleanupCall(sess.ID, inDialog, outDialog, "NORMAL_CLEARING")

	select {
	case <-ctx.Done():
	case <-outCtx.Done():
	}
}

// serveIVR 将入局呼叫交给 IVR Runner 执行指定流程。
func (h *callHandler) serveIVR(ctx context.Context, inDialog *diago.DialogServerSession, flowName string) {
	if h.mod.ivr == nil {
		_ = inDialog.Trying()
		_ = inDialog.Respond(sip.StatusServiceUnavailable, "IVR not configured", nil)
		return
	}
	if err := h.mod.ivr.Run(ctx, inDialog, flowName); err != nil {
		h.mod.logger.Error("ivr failed", "error", err, "flow", flowName)
		_ = inDialog.Hangup(ctx)
	}
}

// rejectNewCall 会话创建失败时向入局方返回 503 或 486（容量满）。
func (h *callHandler) rejectNewCall(inDialog *diago.DialogServerSession, err error) {
	_ = inDialog.Trying()
	code := sip.StatusServiceUnavailable
	if errors.Is(err, cluster.ErrCapacity) {
		code = sip.StatusBusyHere
	}
	_ = inDialog.Respond(code, err.Error(), nil)
}

// calleeUser 解析被叫用户，兼容 webrtc:alice 被拆成 user=webrtc host=alice 的情况。
func calleeUser(req *sip.Request) string {
	if req == nil {
		return ""
	}
	u := req.Recipient.User
	host := req.Recipient.Host
	// 常见误解析：sip:webrtc:alice@127.0.0.1 -> user=webrtc, host=alice
	if u == "webrtc" && host != "" && net.ParseIP(host) == nil && !strings.Contains(host, ":") {
		return "webrtc:" + host
	}
	if u != "" {
		return u
	}
	if t := req.To(); t != nil {
		tu, th := t.Address.User, t.Address.Host
		if tu == "webrtc" && th != "" && net.ParseIP(th) == nil {
			return "webrtc:" + th
		}
		return tu
	}
	return ""
}
