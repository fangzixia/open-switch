// session_meta.go 会话级 CDR/拨号计划元数据与应答时间戳。
package core

import "time"

// SessionMeta 保存 CDR、拨号计划等所需的呼叫上下文元数据。
type SessionMeta struct {
	Caller      string    // 主叫
	Callee      string    // 被叫
	AnsweredAt  time.Time // 首次应答时间
	HangupCause string    // 挂断原因
	HasVideo    bool      // 是否含视频
}

// SetMeta 替换会话元数据（加锁写入）。
func (s *Session) SetMeta(m SessionMeta) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.meta = m
}

// Meta 返回元数据副本。
func (s *Session) Meta() SessionMeta {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.meta
}

// MarkAnswered 在尚未记录时写入应答时间戳。
func (s *Session) MarkAnswered() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.meta.AnsweredAt.IsZero() {
		s.meta.AnsweredAt = time.Now().UTC()
	}
}
