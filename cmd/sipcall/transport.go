// transport.go 封装 diago 客户端传输，并从日志捕获动态 UDP 绑定端口。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/emiago/diago"
	"github.com/emiago/diago/media"
	"github.com/emiago/sipgo"
)

// bindCapture 从 diago 日志中捕获实际 UDP 绑定地址（动态端口场景）。
type bindCapture struct {
	mu   sync.Mutex
	host string
	port int
}

// captureHandler 包装 slog.Handler，拦截 "Listening on transport" 记录以填充 bindCapture。
type captureHandler struct {
	inner slog.Handler
	cap   *bindCapture
}

func (h *captureHandler) Enabled(ctx context.Context, level slog.Level) bool {
	return h.inner.Enabled(ctx, level)
}

// Handle 透传日志并在绑定完成时记录端口。
func (h *captureHandler) Handle(ctx context.Context, r slog.Record) error {
	if r.Message == "Listening on transport" {
		r.Attrs(func(a slog.Attr) bool {
			if a.Key == "addr" {
				host, port, err := splitHostPort(a.Value.String(), 0)
				if err == nil && port != 0 {
					h.cap.mu.Lock()
					h.cap.host, h.cap.port = host, port
					h.cap.mu.Unlock()
				}
			}
			return true
		})
	}
	return h.inner.Handle(ctx, r)
}

// WithAttrs 返回附加属性的新 Handler（slog 接口要求）。
func (h *captureHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &captureHandler{inner: h.inner.WithAttrs(attrs), cap: h.cap}
}

// WithGroup 返回带日志分组的新 Handler（slog 接口要求）。
func (h *captureHandler) WithGroup(name string) slog.Handler {
	return &captureHandler{inner: h.inner.WithGroup(name), cap: h.cap}
}

// diagoClient 封装 UA、diago 实例及绑定地址捕获。
type diagoClient struct {
	ua  *sipgo.UserAgent
	dg  *diago.Diago
	cap *bindCapture
}

// newDiagoClient 创建 UDP diago 客户端；bindPort 为 0 时由系统分配端口。
func newDiagoClient(_ *slog.Logger, bindHost string, bindPort int) (*diagoClient, error) {
	ua, err := sipgo.NewUA(sipgo.WithUserAgent("sipcall"))
	if err != nil {
		return nil, err
	}
	cap := &bindCapture{}
	inner := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo})
	logger := slog.New(&captureHandler{inner: inner, cap: cap})
	tran := diago.Transport{
		Transport: "udp",
		BindHost:  bindHost,
		BindPort:  bindPort,
	}
	dg := diago.NewDiago(ua,
		diago.WithTransport(tran),
		diago.WithMediaConfig(diago.MediaConfig{
			Codecs: []media.Codec{media.CodecAudioUlaw, media.CodecAudioAlaw, media.CodecTelephoneEvent8000},
		}),
		diago.WithLogger(logger),
	)
	return &diagoClient{ua: ua, dg: dg, cap: cap}, nil
}

// Close 释放 SIP UA 资源。
func (c *diagoClient) Close() {
	c.ua.Close()
}

// waitBind 轮询直至捕获到非零 UDP 端口或超时。
func (c *diagoClient) waitBind(timeout time.Duration) (host string, port int, err error) {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		c.cap.mu.Lock()
		host, port = c.cap.host, c.cap.port
		c.cap.mu.Unlock()
		if port != 0 {
			if host == "" {
				host = "127.0.0.1"
			}
			return host, port, nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return "", 0, fmt.Errorf("transport bind timeout")
}

// writePeerPort 将 peer 实际监听地址写入 data/peer.port，供 E2E 脚本读取。
func writePeerPort(host string, port int) error {
	dir := "data"
	_ = os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "peer.port")
	return os.WriteFile(path, []byte(fmt.Sprintf("%s:%d", host, port)), 0o644)
}
