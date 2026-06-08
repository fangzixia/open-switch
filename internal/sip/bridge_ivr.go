// bridge_ivr.go 将入局对话桥接到注册分机或启动 IVR 流程。
package sip

import (
	"context"
	"time"

	"github.com/emiago/diago"
	"github.com/open-switch/open-switch/internal/core"
)

// bridgeFromIVR 供 IVR Runner 在流程结束后转接至 SIP 分机（入局已应答）。
func (m *Module) bridgeFromIVR(ctx context.Context, inDialog *diago.DialogServerSession, from, to string) error {
	h := &callHandler{mod: m}
	return h.serveBridgeAnswered(ctx, inDialog, from, to)
}

// serveBridgeAnswered 与 serveSIPBridge 类似，但跳过 Trying/Ringing/Answer（IVR 已建立媒体）。
func (h *callHandler) serveBridgeAnswered(ctx context.Context, inDialog *diago.DialogServerSession, from, to string) error {
	meta := core.SessionMeta{Caller: from, Callee: to}
	sess, err := h.mod.ctrl.CreateSessionMeta(meta)
	if err != nil {
		return err
	}
	inLeg, err := h.mod.ctrl.AddLeg(sess.ID, core.LegTypeSIP, from)
	if err != nil {
		_ = inDialog.Hangup(ctx)
		return err
	}
	h.mod.trackDialog(inDialog.ID, sess.ID, inLeg.ID)

	recipient := h.mod.resolveRecipient(to)
	bridge := diago.NewBridge()
	if err := h.mod.ctrl.AnswerLeg(sess.ID, inLeg.ID); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, err.Error())
		return err
	}
	if err := bridge.AddDialogSession(inDialog); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, err.Error())
		return err
	}

	inviteCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	outDialog, err := h.mod.dg.InviteBridge(inviteCtx, recipient, &bridge, diago.InviteOptions{})
	if err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, nil, "BRIDGE_FAILED")
		return err
	}

	outLeg, err := h.mod.ctrl.AddLeg(sess.ID, core.LegTypeSIP, to)
	if err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, outDialog, err.Error())
		return err
	}
	h.mod.trackDialog(outDialog.ID, sess.ID, outLeg.ID)

	if err := h.mod.ctrl.AnswerLeg(sess.ID, outLeg.ID); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, outDialog, err.Error())
		return err
	}
	if err := h.mod.ctrl.Bridge(sess.ID, inLeg.ID, outLeg.ID); err != nil {
		h.mod.cleanupCall(sess.ID, inDialog, outDialog, err.Error())
		return err
	}

	select {
	case <-ctx.Done():
	case <-outDialog.Context().Done():
	}
	h.mod.cleanupCall(sess.ID, inDialog, outDialog, "NORMAL_CLEARING")
	return nil
}
