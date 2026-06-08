// Package interop 定义 SIP 模块与 WebRTC 网关之间的解耦接口，避免循环依赖。
package interop

import (
	"context"

	"github.com/emiago/diago"
)

// SIPDialer 发起出站 SIP 呼叫（由 sip.Module 实现）。
type SIPDialer interface {
	Invite(ctx context.Context, to string, opts diago.InviteOptions) (*diago.DialogClientSession, error)
}

// WebRTCInbound 将 SIP INVITE 桥接到已等待的浏览器会话（由 webrtc.Gateway 实现）。
type WebRTCInbound interface {
	// WebRTCUserFromSIPTo 从 SIP Request-URI/To 解析 WebRTC 用户名。
	WebRTCUserFromSIPTo(to string) (string, bool)
	// AttachSIPInbound 接管该用户已注册的浏览器腿，并将 RTP 代理到已应答的 in 对话。
	AttachSIPInbound(ctx context.Context, in *diago.DialogServerSession, user string) error
}
