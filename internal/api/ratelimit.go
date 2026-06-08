// ratelimit.go 按客户端 IP 的令牌桶限流中间件。
package api

import (
	"net/http"
	"sync"
	"time"
)

// Limiter 对新建呼叫施加并发上限与 CPS（每秒呼叫数）令牌桶限流。
type Limiter struct {
	maxConcurrent int
	maxCPS        float64

	mu        sync.Mutex
	active    int
	tokens    float64
	lastToken time.Time
}

// NewLimiter 创建限流器；maxCPS 为每秒允许的新呼叫令牌 refill 速率。
func NewLimiter(maxConcurrent int, maxCPS float64) *Limiter {
	return &Limiter{
		maxConcurrent: maxConcurrent,
		maxCPS:        maxCPS,
		tokens:        maxCPS,
		lastToken:     time.Now(),
	}
}

// AllowNewCall 尝试占用一个并发槽并消耗一枚令牌；成功返回 true。
func (l *Limiter) AllowNewCall() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	now := time.Now()
	elapsed := now.Sub(l.lastToken).Seconds()
	// 按经过时间补充令牌，上限为 maxCPS。
	l.tokens += elapsed * l.maxCPS
	if l.tokens > l.maxCPS {
		l.tokens = l.maxCPS
	}
	l.lastToken = now

	if l.active >= l.maxConcurrent {
		return false
	}
	if l.tokens < 1 {
		return false
	}
	l.tokens--
	l.active++
	return true
}

// Release 在呼叫结束或请求完成时释放并发计数（不归还 CPS 令牌）。
func (l *Limiter) Release() {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active > 0 {
		l.active--
	}
}

// Middleware 对创建会话/外呼/WebRTC 入口路径在请求前后做限流检查。
func (l *Limiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost && (r.URL.Path == "/api/v1/sessions" ||
			r.URL.Path == "/api/v1/webrtc/call" || r.URL.Path == "/api/v1/webrtc/wait" ||
			r.URL.Path == "/api/v1/calls/originate") {
			if !l.AllowNewCall() {
				http.Error(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			// 请求处理结束后释放；hangup 路径在 handler 内单独 Release。
			defer l.Release()
		}
		next.ServeHTTP(w, r)
	})
}
