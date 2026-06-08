// session.go 聚合多条腿与桥接的呼叫会话。
package core

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

// Session 表示一次呼叫的聚合状态，可包含多条腿与一个桥接。
type Session struct {
	ID        string              // 会话唯一 ID
	State     State               // 会话级状态
	Legs      map[string]*CallLeg // 腿 ID → 腿
	Bridge    *Bridge             // 可选的双腿桥接
	CreatedAt time.Time
	meta      SessionMeta

	mu sync.RWMutex
}

// NewSession 创建处于 idle 状态、无腿的新会话。
func NewSession() *Session {
	return &Session{
		ID:        uuid.NewString(),
		State:     StateIdle,
		Legs:      make(map[string]*CallLeg),
		CreatedAt: time.Now().UTC(),
	}
}

// AddLeg 将会话 ID 写入腿并注册到本会话（调用方需持有会话锁策略一致）。
func (s *Session) AddLeg(leg *CallLeg) {
	s.mu.Lock()
	defer s.mu.Unlock()
	leg.CallID = s.ID
	s.Legs[leg.ID] = leg
}

// GetLeg 按 ID 查找腿。
func (s *Session) GetLeg(id string) (*CallLeg, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	leg, ok := s.Legs[id]
	return leg, ok
}

// Transition 在状态机允许时会话迁移到 next。
func (s *Session) Transition(next State) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.State.CanTransitionTo(next) {
		return ErrInvalidTransition
	}
	s.State = next
	return nil
}

// LegCount 返回当前腿数量。
func (s *Session) LegCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.Legs)
}
