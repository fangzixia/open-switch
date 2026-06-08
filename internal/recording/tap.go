// Package recording 提供按呼叫落盘原始 RTP 载荷的调试/审计能力。
package recording

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Tap 在指定目录下为每次呼叫创建独立捕获文件。
type Tap struct {
	dir string
	mu  sync.Mutex
}

// NewTap 创建 RTP 落盘器。
func NewTap(dir string) *Tap {
	return &Tap{dir: dir}
}

// Open 为 callID 创建带时间戳的 .rtp 文件（调用方负责关闭）。
func (t *Tap) Open(callID string) (*os.File, error) {
	if err := os.MkdirAll(t.dir, 0o755); err != nil {
		return nil, err
	}
	name := fmt.Sprintf("%s_%s.rtp", callID, time.Now().Format("20060102T150405"))
	return os.Create(filepath.Join(t.dir, name))
}
