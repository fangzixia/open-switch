// leg.go 单条呼叫腿的状态机与快照。
package core

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// CallLeg 表示会话中的一条呼叫腿（SIP 或 WebRTC 端点）。
type CallLeg struct {
	ID        string  // 腿唯一 ID
	CallID    string  // 所属会话 ID
	Type      LegType // 接入类型
	State     State   // 当前状态
	Address   string  // 对端地址或标识
	CreatedAt time.Time

	mu sync.RWMutex
}

// NewCallLeg 创建处于 idle 状态的新呼叫腿。
func NewCallLeg(callID string, legType LegType, address string) *CallLeg {
	return &CallLeg{
		ID:        uuid.NewString(),
		CallID:    callID,
		Type:      legType,
		State:     StateIdle,
		Address:   address,
		CreatedAt: time.Now().UTC(),
	}
}

// Transition 在状态机允许时将腿迁移到 next。
func (l *CallLeg) Transition(next State) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.State.CanTransitionTo(next) {
		return ErrInvalidTransition
	}
	l.State = next
	return nil
}

// Snapshot 返回腿 ID、会话 ID、类型与状态的只读副本。
func (l *CallLeg) Snapshot() (id string, callID string, legType LegType, state State) {
	l.mu.RLock()
	defer l.mu.RUnlock()
	return l.ID, l.CallID, l.Type, l.State
}
