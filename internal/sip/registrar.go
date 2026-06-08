// registrar.go 维护分机 REGISTER 绑定（Contact 地址与过期清理）。
package sip

import (
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/emiago/sipgo"
	"github.com/emiago/sipgo/sip"
	"github.com/icholy/digest"
)

// Registrar 处理 SIP REGISTER（Digest 认证）并维护分机 Contact 绑定。
type Registrar struct {
	realm  string
	auth   AuthProvider
	logger *slog.Logger

	mu       sync.RWMutex
	chal     digest.Challenge // 最近一次 401 下发的质询，供校验复用
	bindings map[string]sip.Uri
}

// NewRegistrar 创建 REGISTER 处理器；auth 为 nil 时使用空 mapAuth。
func NewRegistrar(realm string, auth AuthProvider, logger *slog.Logger) *Registrar {
	if auth == nil {
		auth = mapAuth{}
	}
	return &Registrar{
		realm:    realm,
		auth:     auth,
		logger:   logger,
		bindings: make(map[string]sip.Uri),
	}
}

// Attach 在 sipgo 服务器上注册 REGISTER 请求处理器。
func (r *Registrar) Attach(srv *sipgo.Server) {
	srv.OnRegister(r.handleRegister)
}

// Lookup 按用户名查询最近一次 REGISTER 绑定的 Contact URI。
func (r *Registrar) Lookup(username string) (sip.Uri, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	uri, ok := r.bindings[username]
	return uri, ok
}

// handleRegister 处理 REGISTER：401 质询 → Digest 校验 → 更新 bindings → 200 OK。
func (r *Registrar) handleRegister(req *sip.Request, tx sip.ServerTransaction) {
	h := req.GetHeader("Authorization")
	if h == nil {
		r.mu.Lock()
		r.chal = digest.Challenge{
			Realm:     r.realm,
			Nonce:     fmt.Sprintf("%d", time.Now().UnixMicro()),
			Opaque:    "open-switch",
			Algorithm: "MD5",
		}
		chal := r.chal
		r.mu.Unlock()

		res := sip.NewResponseFromRequest(req, 401, "Unauthorized", nil)
		res.AppendHeader(sip.NewHeader("WWW-Authenticate", chal.String()))
		_ = tx.Respond(res)
		return
	}

	cred, err := digest.ParseCredentials(h.Value())
	if err != nil {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 401, "Bad credentials", nil))
		return
	}

	pass, ok := r.auth.Password(cred.Username)
	if !ok {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 403, "Forbidden", nil))
		return
	}

	r.mu.RLock()
	chal := r.chal
	r.mu.RUnlock()

	digCred, err := digest.Digest(&chal, digest.Options{
		Method:   "REGISTER",
		URI:      cred.URI,
		Username: cred.Username,
		Password: pass,
	})
	if err != nil || cred.Response != digCred.Response {
		_ = tx.Respond(sip.NewResponseFromRequest(req, 401, "Unauthorized", nil))
		return
	}

	addr, ok := contactBinding(req, cred.Username)
	if ok {
		r.mu.Lock()
		r.bindings[cred.Username] = addr
		r.mu.Unlock()
		r.logger.Info("sip register", "user", cred.Username, "contact", addr.String())
	} else {
		r.logger.Warn("sip register missing usable contact", "user", cred.Username, "source", req.Source())
	}

	_ = tx.Respond(sip.NewResponseFromRequest(req, 200, "OK", nil))
}

// contactBinding 从 Contact 与 UDP 源地址推导可达 URI。
// 软终端常在 Contact 里写 port=0，需用包源端口补全（联调/E2E 关键路径）。
func contactBinding(req *sip.Request, username string) (sip.Uri, bool) {
	src := req.Source()
	srcHost, srcPort, _ := sip.ParseAddr(src)

	var addr sip.Uri
	if contact := req.Contact(); contact != nil {
		addr = contact.Address
	} else {
		addr.User = username
	}
	if addr.User == "" {
		addr.User = username
	}
	if addr.Port == 0 && srcPort > 0 {
		addr.Port = srcPort
	}
	if addr.Host == "" || addr.Host == "0.0.0.0" {
		if srcHost != "" {
			addr.Host = srcHost
		} else {
			addr.Host = "127.0.0.1"
		}
	}
	return addr, addr.Host != "" && addr.Port > 0
}

// ListBindings 返回当前注册表快照（运维/调试）。
func (r *Registrar) ListBindings() map[string]string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make(map[string]string, len(r.bindings))
	for user, uri := range r.bindings {
		out[user] = uri.String()
	}
	return out
}
