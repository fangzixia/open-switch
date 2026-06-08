// Package core 呼叫中心核心：会话、呼叫腿、桥接、状态机与事件总线。
package core

import (
	"sync"
	"time"

	"github.com/open-switch/open-switch/internal/metrics"
	pkgevt "github.com/open-switch/open-switch/pkg/events"
)

// CallController 管理活跃会话的生命周期并发布域事件。
type CallController struct {
	mu           sync.RWMutex
	sessions     map[string]*Session
	bus          *EventBus
	metrics      *metrics.Registry
	onHangup     func(*Session)
	onCreate     func(*Session)
	beforeCreate func(*Session) error
}

// OnHangup 注册挂断回调，在从索引移除会话之前执行（如写 CDR）。
func (c *CallController) OnHangup(fn func(*Session)) {
	c.onHangup = fn
}

// OnCreate 注册会话已写入索引后的回调。
func (c *CallController) OnCreate(fn func(*Session)) {
	c.onCreate = fn
}

// BeforeCreate 注册创建前钩子；返回 error 则拒绝创建（如集群容量）。
func (c *CallController) BeforeCreate(fn func(*Session) error) {
	c.beforeCreate = fn
}

// NewCallController 构造呼叫控制器。
func NewCallController(bus *EventBus, m *metrics.Registry) *CallController {
	return &CallController{
		sessions: make(map[string]*Session),
		bus:      bus,
		metrics:  m,
	}
}

// CreateSessionMeta 使用给定元数据创建并注册会话。
func (c *CallController) CreateSessionMeta(meta SessionMeta) (*Session, error) {
	s := NewSession()
	s.meta = meta
	if c.beforeCreate != nil {
		if err := c.beforeCreate(s); err != nil {
			return nil, err
		}
	}
	c.mu.Lock()
	c.sessions[s.ID] = s
	c.mu.Unlock()
	c.metrics.IncActiveCalls()
	if c.onCreate != nil {
		c.onCreate(s)
	}
	c.bus.Publish(pkgevt.Event{
		Name:   pkgevt.ChannelCreate,
		CallID: s.ID,
		Fields: map[string]string{"state": string(s.State)},
	})
	return s, nil
}

// CreateSession 创建空元数据的会话。
func (c *CallController) CreateSession() (*Session, error) {
	return c.CreateSessionMeta(SessionMeta{})
}

// GetSession 按 ID 查找会话。
func (c *CallController) GetSession(id string) (*Session, bool) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	s, ok := c.sessions[id]
	return s, ok
}

// AddLeg 向会话添加腿并发布 ChannelCreate；首条腿时将会话置为振铃。
func (c *CallController) AddLeg(sessionID string, legType LegType, address string) (*CallLeg, error) {
	s, ok := c.GetSession(sessionID)
	if !ok {
		return nil, ErrSessionNotFound
	}
	leg := NewCallLeg(sessionID, legType, address)
	s.AddLeg(leg)
	if err := leg.Transition(StateRinging); err != nil {
		return nil, err
	}
	if s.LegCount() == 1 {
		_ = s.Transition(StateRinging)
	}
	c.bus.Publish(pkgevt.Event{
		Name:   pkgevt.ChannelCreate,
		CallID: sessionID,
		LegID:  leg.ID,
		Fields: map[string]string{"type": string(legType), "address": address},
	})
	return leg, nil
}

// AnswerLeg 将指定腿与会话标记为已应答。
func (c *CallController) AnswerLeg(sessionID, legID string) error {
	s, ok := c.GetSession(sessionID)
	if !ok {
		return ErrSessionNotFound
	}
	leg, ok := s.GetLeg(legID)
	if !ok {
		return ErrLegNotInSession
	}
	if err := leg.Transition(StateAnswered); err != nil {
		return err
	}
	_ = s.Transition(StateAnswered)
	s.MarkAnswered()
	c.bus.Publish(pkgevt.Event{
		Name:   pkgevt.ChannelAnswer,
		CallID: sessionID,
		LegID:  legID,
	})
	return nil
}

// Bridge 在会话内建立两条腿之间的桥接（每会话仅允许一个）。
func (c *CallController) Bridge(sessionID, legA, legB string) error {
	s, ok := c.GetSession(sessionID)
	if !ok {
		return ErrSessionNotFound
	}
	if s.Bridge != nil {
		return ErrBridgeExists
	}
	if _, ok := s.GetLeg(legA); !ok {
		return ErrLegNotInSession
	}
	if _, ok := s.GetLeg(legB); !ok {
		return ErrLegNotInSession
	}
	s.mu.Lock()
	s.Bridge = NewBridge(sessionID, legA, legB)
	s.mu.Unlock()
	c.bus.Publish(pkgevt.Event{
		Name:   pkgevt.ChannelBridge,
		CallID: sessionID,
		Fields: map[string]string{"leg_a": legA, "leg_b": legB},
	})
	return nil
}

// Hangup 结束会话内所有腿、触发回调并从索引移除。
func (c *CallController) Hangup(sessionID, cause string) error {
	s, ok := c.GetSession(sessionID)
	if !ok {
		return ErrSessionNotFound
	}
	s.mu.Lock()
	for _, leg := range s.Legs {
		if leg.State != StateEnded {
			leg.State = StateEnded
		}
	}
	s.State = StateEnded
	s.meta.HangupCause = cause
	if s.Bridge != nil {
		s.Bridge.Active = false
	}
	s.mu.Unlock()

	if c.onHangup != nil {
		c.onHangup(s)
	}

	c.bus.Publish(pkgevt.Event{
		Name:   pkgevt.ChannelHangup,
		CallID: sessionID,
		Fields: map[string]string{"cause": cause},
	})

	c.mu.Lock()
	delete(c.sessions, sessionID)
	c.mu.Unlock()
	c.metrics.DecActiveCalls()
	return nil
}

// ActiveSessions 返回当前活跃会话数。
func (c *CallController) ActiveSessions() int {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.sessions)
}

// ListSessions 返回所有活跃会话的快照列表（用于 API 展示）。
func (c *CallController) ListSessions() []SessionSnapshot {
	c.mu.RLock()
	defer c.mu.RUnlock()
	out := make([]SessionSnapshot, 0, len(c.sessions))
	for _, s := range c.sessions {
		s.mu.RLock()
		out = append(out, SessionSnapshot{
			ID:        s.ID,
			State:     s.State,
			Caller:    s.meta.Caller,
			Callee:    s.meta.Callee,
			Legs:      len(s.Legs),
			CreatedAt: s.CreatedAt,
			HasVideo:  s.meta.HasVideo,
		})
		s.mu.RUnlock()
	}
	return out
}

// SessionSnapshot 会话的只读摘要，供 HTTP API 序列化。
type SessionSnapshot struct {
	ID        string    `json:"id"`
	State     State     `json:"state"`
	Caller    string    `json:"caller,omitempty"`
	Callee    string    `json:"callee,omitempty"`
	Legs      int       `json:"legs"`
	CreatedAt time.Time `json:"created_at"`
	HasVideo  bool      `json:"has_video"`
}

// Drain 在超时前轮询等待所有会话挂断（关停流程使用）。
func (c *CallController) Drain(timeout time.Duration) {
	deadline := time.Now().Add(timeout)
	for c.ActiveSessions() > 0 && time.Now().Before(deadline) {
		time.Sleep(100 * time.Millisecond)
	}
}
