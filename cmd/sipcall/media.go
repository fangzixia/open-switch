// media.go 联调侧 RTP 发测试音、统计收包并输出 media_rx 判定。
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/emiago/diago"
	"github.com/open-switch/open-switch/internal/testmedia"
)

// runMediaSender 若 tone 为 true，在后台向对话持续发送 PCMU 测试音。
func runMediaSender(ctx context.Context, sess diago.DialogSession, tone bool, logger *slog.Logger) context.CancelFunc {
	if !tone {
		return func() {}
	}
	mctx, cancel := context.WithCancel(ctx)
	go func() {
		if err := testmedia.PumpUlawTone(mctx, sess, testmedia.DefaultToneHz); err != nil && mctx.Err() == nil {
			logger.Warn("tone send ended", "error", err)
		}
	}()
	return cancel
}

// finishMediaCheck 在 expect 为 true 时监测入向 RTP 并输出 E2E 可解析的 media_rx 行。
func finishMediaCheck(sess diago.DialogSession, expect bool, window time.Duration, logger *slog.Logger) error {
	if !expect {
		return nil
	}
	st := testmedia.MonitorUlawRTP(sess.Context(), sess, window)
	line := st.LogLine()
	logger.Info(line)
	fmt.Fprintln(os.Stderr, line)
	if !st.OK {
		return fmt.Errorf("inbound media check failed: %s", line)
	}
	return nil
}

// mediaWindow 返回媒体检测窗口；无固定通话时长时使用 12s 默认值。
func mediaWindow(duration time.Duration) time.Duration {
	if duration <= 0 {
		return 12 * time.Second
	}
	return duration
}
