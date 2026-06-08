// auth.go 将 Store 快照适配为 SIP 模块的密码查询接口。
package store

// AuthAdapter 基于 Store 快照实现 SIP 注册/呼叫的密码查询。
type AuthAdapter struct {
	s *Store
}

// Auth 返回可用于 sip.AuthProvider 的适配器。
func (s *Store) Auth() *AuthAdapter {
	return &AuthAdapter{s: s}
}

// Password 实现 sip.AuthProvider：从快照查找分机密码。
func (a *AuthAdapter) Password(username string) (string, bool) {
	return a.s.Snapshot().Password(username)
}
