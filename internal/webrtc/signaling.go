// signaling.go WebRTC 网关 HTTP JSON 与 SDP 协商辅助函数。
package webrtc

import (
	"encoding/json"
	"io"
	"net/http"
)

// readJSON 从请求体解析 JSON（上限 1 MiB），解析完成后关闭 Body。
func readJSON(r *http.Request, v any) error {
	defer r.Body.Close()
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		return err
	}
	return json.Unmarshal(body, v)
}

// writeJSON 以 application/json 编码响应。
func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
