// auth.go SIP Digest 认证与分机密码提供者适配。
package sip

// AuthProvider 为 SIP Digest 认证提供分机密码查询。
type AuthProvider interface {
	Password(username string) (string, bool)
}

// mapAuth 静态 YAML 用户表到 AuthProvider 的适配。
type mapAuth map[string]string

func (m mapAuth) Password(username string) (string, bool) {
	p, ok := m[username]
	return p, ok
}

// multiAuth 按顺序询问多个 AuthProvider，首个命中即返回。
type multiAuth struct {
	providers []AuthProvider
}

// MultiAuth 合并多个认证源（如管理库 + 配置文件）。
func MultiAuth(providers ...AuthProvider) AuthProvider {
	return &multiAuth{providers: providers}
}

func (m *multiAuth) Password(username string) (string, bool) {
	for _, p := range m.providers {
		if pass, ok := p.Password(username); ok {
			return pass, true
		}
	}
	return "", false
}
