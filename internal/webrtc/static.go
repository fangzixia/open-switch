// static.go 内嵌并对外提供 WebRTC 浏览器演示页（/demo/）。
package webrtc

import (
	"embed"
	"io/fs"
	"net/http"
)

// staticFS 内嵌 WebRTC 演示页静态资源（/demo/ 路由提供）。
//
//go:embed static/*
var staticFS embed.FS

// serveDemo 提供 /demo/ 下的内嵌 HTML/JS 演示客户端。
func (g *Gateway) serveDemo(w http.ResponseWriter, r *http.Request) {
	sub, err := fs.Sub(staticFS, "static")
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	http.StripPrefix("/demo/", http.FileServer(http.FS(sub))).ServeHTTP(w, r)
}
