// admin.go 管理面 HTTP：配置热重载、节点排空/就绪。
package api

import (
	"net"
	"net/http"
	"strings"
)

// adminReload 触发配置热重载；需 X-Admin-Token 或未配置 token 时仅允许本机访问。
func (s *Server) adminReload(w http.ResponseWriter, r *http.Request) {
	if s.adminToken != "" && r.Header.Get("X-Admin-Token") != s.adminToken {
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	if s.adminToken == "" {
		host := r.RemoteAddr
		if h, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
			host = h
		}
		ip := net.ParseIP(strings.Trim(host, "[]"))
		// 未设置 admin.token 时仅允许回环地址调用，避免远程任意重载。
		if ip != nil && !ip.IsLoopback() {
			http.Error(w, "reload only from localhost without admin.token", http.StatusForbidden)
			return
		}
	}
	if s.reloadFn == nil {
		http.Error(w, "reload not configured", http.StatusNotImplemented)
		return
	}
	if err := s.reloadFn(); err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	writeJSON(w, map[string]string{"status": "reloaded"})
}

// SetReloadFunc 注入由应用层提供的配置重载回调。
func (s *Server) SetReloadFunc(fn func() error) {
	s.reloadFn = fn
}
