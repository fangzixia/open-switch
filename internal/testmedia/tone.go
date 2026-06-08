// Package testmedia 提供 E2E/联调用的测试音发送与入向 RTP 能量检测。
package testmedia

import (
	"context"
	"errors"
	"io"
	"math"
	"time"

	"github.com/emiago/diago"
	"github.com/emiago/diago/audio"
)

const (
	DefaultToneHz     = 440
	FrameSamples      = 160 // 8kHz PCMU 每帧 20ms
	MinPackets        = 15  // 判定有媒体的最少包数
	MinEnergyPerFrame = 400 // 每帧能量阈值（非静音）
)

// Stats 入向 RTP 监测统计。
type Stats struct {
	Packets int   // 收到的 RTP 包数
	Energy  int64 // 载荷能量累计（用于区分静音与有效媒体）
	OK      bool  // 是否达到 MinPackets 与能量阈值
}

// WaitReady 阻塞直到对话 RTP 读写器就绪或超时。
func WaitReady(sess diago.DialogSession, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		dm := sess.Media()
		if dm != nil && dm.RTPPacketWriter != nil && dm.RTPPacketReader != nil {
			return nil
		}
		time.Sleep(50 * time.Millisecond)
	}
	return errors.New("media not ready")
}

// PumpUlawTone 向对话持续发送 PCMU 正弦测试音，直至 ctx 取消。
func PumpUlawTone(ctx context.Context, sess diago.DialogSession, hz int) error {
	if err := WaitReady(sess, 5*time.Second); err != nil {
		return err
	}
	w := sess.Media().RTPPacketWriter
	if w == nil {
		return errors.New("no rtp writer")
	}
	if hz <= 0 {
		hz = DefaultToneHz
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	phase := 0.0
	step := 2 * math.Pi * float64(hz) / 8000.0
	lpcm := make([]byte, FrameSamples*2)
	ulaw := make([]byte, FrameSamples)
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			for i := 0; i < FrameSamples; i++ {
				sample := int16(12000 * math.Sin(phase))
				phase += step
				lpcm[i*2] = byte(sample)
				lpcm[i*2+1] = byte(sample >> 8)
			}
			if _, err := audio.EncodeUlawTo(ulaw, lpcm); err != nil {
				return err
			}
			if _, err := w.Write(ulaw); err != nil {
				return err
			}
		}
	}
}

// MonitorUlawRTP 读取入向 RTP 并判断是否收到非静音媒体。
func MonitorUlawRTP(ctx context.Context, sess diago.DialogSession, window time.Duration) Stats {
	var st Stats
	if err := WaitReady(sess, 5*time.Second); err != nil {
		return st
	}
	r := sess.Media().RTPPacketReader
	if r == nil {
		return st
	}
	buf := make([]byte, 512)
	deadline := time.Now().Add(window)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			st.OK = st.Packets >= MinPackets && st.Energy >= int64(MinEnergyPerFrame)*int64(MinPackets)/2
			return st
		default:
		}
		n, err := readWithTimeout(r, buf, 250*time.Millisecond)
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			continue
		}
		if n <= 0 {
			continue
		}
		st.Packets++
		payload := buf[:n]
		var e int64
		for _, b := range payload {
			d := int64(b) - 255
			if d < 0 {
				d = -d
			}
			e += d
		}
		st.Energy += e
	}
	st.OK = st.Packets >= MinPackets && st.Energy >= int64(MinEnergyPerFrame)*int64(MinPackets)/2
	return st
}

// LogLine 输出供 E2E 脚本匹配的行（如 media_rx packets=… ok=true）。
func (s Stats) LogLine() string {
	ok := "false"
	if s.OK {
		ok = "true"
	}
	return "media_rx packets=" + itoa(s.Packets) + " energy=" + itoa64(s.Energy) + " ok=" + ok
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [12]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}

// readWithTimeout 带超时的 Read，避免 MonitorUlawRTP 在无包时永久阻塞。
func readWithTimeout(r io.Reader, buf []byte, timeout time.Duration) (int, error) {
	type res struct {
		n   int
		err error
	}
	ch := make(chan res, 1)
	go func() {
		n, err := r.Read(buf)
		ch <- res{n, err}
	}()
	select {
	case <-time.After(timeout):
		return 0, errors.New("read timeout")
	case out := <-ch:
		return out.n, out.err
	}
}

func itoa64(n int64) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	neg := n < 0
	if neg {
		n = -n
	}
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		b[i] = '-'
	}
	return string(b[i:])
}
