// Package api 提供软交换机的 HTTP 控制面：会话、外呼、健康检查与集群管理。
package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/emiago/diago"
	"github.com/open-switch/open-switch/internal/cluster"
	"github.com/open-switch/open-switch/internal/core"
	"github.com/open-switch/open-switch/internal/interop"
	"github.com/open-switch/open-switch/internal/metrics"
)

// Server 将呼叫控制、SIP 外呼、限流与集群状态暴露为 REST API。
type Server struct {
	ctrl       *core.CallController
	dialer     interop.SIPDialer
	limiter    *Limiter
	cluster    *cluster.Registry
	metrics    *metrics.Registry
	adminToken string
	reloadFn   func() error
}

// NewServer 构造 API 服务实例。
func NewServer(ctrl *core.CallController, dialer interop.SIPDialer, limiter *Limiter, cl *cluster.Registry, m *metrics.Registry, adminToken string) *Server {
	return &Server{ctrl: ctrl, dialer: dialer, limiter: limiter, cluster: cl, metrics: m, adminToken: adminToken}
}

// Register 向 ServeMux 注册所有 API 路由。
func (s *Server) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /healthz", s.healthz)
	mux.HandleFunc("GET /readyz", s.readyz)
	mux.HandleFunc("POST /api/v1/drain", s.drain)
	mux.HandleFunc("GET /api/v1/cluster/nodes", s.clusterNodes)
	mux.HandleFunc("GET /api/v1/sessions", s.listSessions)
	mux.HandleFunc("GET /api/v1/sessions/{id}", s.getSession)
	mux.HandleFunc("POST /api/v1/sessions", s.createSession)
	mux.HandleFunc("POST /api/v1/sessions/{id}/hangup", s.hangup)
	mux.HandleFunc("POST /api/v1/calls/originate", s.originate)
	mux.HandleFunc("POST /api/v1/admin/reload", s.adminReload)
}

// Handler 返回带可选限流中间件的处理链。
func (s *Server) Handler(mux *http.ServeMux) http.Handler {
	if s.limiter == nil {
		return mux
	}
	return s.limiter.Middleware(mux)
}

// healthz 存活探针，始终返回 200。
func (s *Server) healthz(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

// listSessions 列出当前会话及活跃数量。
func (s *Server) listSessions(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, map[string]any{
		"sessions": s.ctrl.ListSessions(),
		"active":   s.ctrl.ActiveSessions(),
	})
}

// getSession 按 ID 返回单条会话元数据。
func (s *Server) getSession(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	sess, ok := s.ctrl.GetSession(id)
	if !ok {
		http.Error(w, "not found", http.StatusNotFound)
		return
	}
	meta := sess.Meta()
	writeJSON(w, map[string]any{
		"id":         sess.ID,
		"state":      sess.State,
		"caller":     meta.Caller,
		"callee":     meta.Callee,
		"created_at": sess.CreatedAt,
		"has_video":  meta.HasVideo,
		"legs":       sess.LegCount(),
	})
}

// createSession 创建空会话并返回 call_id。
func (s *Server) createSession(w http.ResponseWriter, _ *http.Request) {
	sess, err := s.ctrl.CreateSession()
	if err != nil {
		writeCreateError(w, err)
		return
	}
	writeJSON(w, map[string]string{"call_id": sess.ID})
}

// hangup 挂断指定会话；若配置了限流则释放并发槽位。
func (s *Server) hangup(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("id")
	if id == "" {
		http.Error(w, "missing id", http.StatusBadRequest)
		return
	}
	if err := s.ctrl.Hangup(id, "API_HANGUP"); err != nil {
		http.Error(w, err.Error(), http.StatusNotFound)
		return
	}
	if s.limiter != nil {
		s.limiter.Release()
	}
	w.WriteHeader(http.StatusNoContent)
}

// originate 通过 SIP 向外发起呼叫并绑定到新建会话。
func (s *Server) originate(w http.ResponseWriter, r *http.Request) {
	if s.dialer == nil {
		http.Error(w, "sip not ready", http.StatusServiceUnavailable)
		return
	}
	var req struct {
		From string `json:"from"`
		To   string `json:"to"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if req.To == "" {
		http.Error(w, "to required", http.StatusBadRequest)
		return
	}

	meta := core.SessionMeta{Caller: req.From, Callee: req.To}
	sess, err := s.ctrl.CreateSessionMeta(meta)
	if err != nil {
		writeCreateError(w, err)
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	out, err := s.dialer.Invite(ctx, req.To, diago.InviteOptions{})
	if err != nil {
		_ = s.ctrl.Hangup(sess.ID, "ORIGINATE_FAILED")
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}

	leg, _ := s.ctrl.AddLeg(sess.ID, core.LegTypeSIP, req.To)
	_ = s.ctrl.AnswerLeg(sess.ID, leg.ID)

	writeJSON(w, map[string]any{
		"call_id":   sess.ID,
		"dialog_id": out.ID,
	})
}

// writeJSON 以 application/json 编码响应体。
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}

// writeCreateError 将会话创建错误映射为合适的 HTTP 状态码。
func writeCreateError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, cluster.ErrDraining):
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
	case errors.Is(err, cluster.ErrCapacity):
		http.Error(w, err.Error(), http.StatusTooManyRequests)
	default:
		http.Error(w, err.Error(), http.StatusConflict)
	}
}
