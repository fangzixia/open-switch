// cluster.go 集群节点列表、呼叫迁移与跨节点 HTTP 代理。
package api

import (
	"context"
	"encoding/json"
	"net/http"
	"time"

	"github.com/open-switch/open-switch/internal/cluster"
)

// readyz 就绪探针；节点处于 drain 时返回 503。
func (s *Server) readyz(w http.ResponseWriter, _ *http.Request) {
	if s.cluster != nil && s.cluster.IsDraining() {
		http.Error(w, "draining", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ready"))
}

// drain 开启或关闭排空模式（停止接受新呼叫）。
func (s *Server) drain(w http.ResponseWriter, r *http.Request) {
	if s.cluster == nil {
		http.Error(w, "cluster disabled", http.StatusNotImplemented)
		return
	}
	var req struct {
		Enable bool `json:"enable"`
	}
	if r.Body != nil && r.ContentLength != 0 {
		_ = json.NewDecoder(r.Body).Decode(&req)
	} else {
		// 无请求体时默认开启排空。
		req.Enable = true
	}
	s.cluster.SetDraining(req.Enable)
	if s.metrics != nil {
		s.metrics.SetDraining(req.Enable)
	}
	writeJSON(w, map[string]any{"draining": req.Enable})
}

// clusterNodes 返回集群内各节点信息。
func (s *Server) clusterNodes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	var nodes []cluster.NodeInfo
	var err error
	if s.cluster != nil {
		nodes, err = s.cluster.ListNodes(ctx)
	} else {
		http.Error(w, "cluster disabled", http.StatusNotImplemented)
		return
	}
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	writeJSON(w, map[string]any{"nodes": nodes})
}
