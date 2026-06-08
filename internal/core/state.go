// state.go 呼叫腿/会话状态枚举与合法迁移判定。
package core

// LegType 标识呼叫腿的接入类型（SIP 或 WebRTC）。
type LegType string

const (
	// LegTypeSIP SIP 信令腿。
	LegTypeSIP LegType = "sip"
	// LegTypeWebRTC WebRTC 浏览器腿。
	LegTypeWebRTC LegType = "webrtc"
)

// State 呼叫腿或会话的生命周期状态。
type State string

const (
	// StateIdle 初始空闲。
	StateIdle State = "idle"
	// StateRinging 振铃中。
	StateRinging State = "ringing"
	// StateAnswered 已应答。
	StateAnswered State = "answered"
	// StateHeld 保持中。
	StateHeld State = "held"
	// StateEnded 已结束，不可再迁移。
	StateEnded State = "ended"
)

// CanTransitionTo 判断当前状态是否允许迁移到 next。
func (s State) CanTransitionTo(next State) bool {
	switch s {
	case StateIdle:
		return next == StateRinging || next == StateEnded
	case StateRinging:
		return next == StateAnswered || next == StateEnded
	case StateAnswered:
		return next == StateHeld || next == StateEnded
	case StateHeld:
		return next == StateAnswered || next == StateEnded
	case StateEnded:
		return false
	default:
		return false
	}
}
