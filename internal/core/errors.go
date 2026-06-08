// errors.go 核心域哨兵错误（状态迁移、会话查找等）。
package core

import "errors"

var (
	// ErrInvalidTransition 呼叫腿或会话状态不允许该迁移。
	ErrInvalidTransition = errors.New("invalid leg state transition")
	// ErrSessionNotFound 找不到指定会话。
	ErrSessionNotFound = errors.New("session not found")
	// ErrBridgeExists 会话已存在桥接，不可重复建立。
	ErrBridgeExists = errors.New("bridge already exists")
	// ErrLegNotInSession 指定腿不属于该会话。
	ErrLegNotInSession = errors.New("leg not in session")
)
