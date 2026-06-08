// media_monitor.go 统计 WebRTC 入向 RTP 包数，供联调脚本判定媒体是否到达。
package main

import (
	"fmt"
	"io"
	"sync"
	"time"

	webrtc "github.com/pion/webrtc/v4"
)

// mediaMonitor 在通话保持期间统计入向音视频 RTP 包数与能量。
type mediaMonitor struct {
	wantVideo bool
	mu        sync.Mutex
	audioPkts int
	audioEng  int64
	videoPkts int
}

// newMediaMonitor 创建入向 RTP 统计器；wantVideo 为 true 时要求至少收到 1 个视频包。
func newMediaMonitor(wantVideo bool) *mediaMonitor {
	return &mediaMonitor{wantVideo: wantVideo}
}

// attachExisting 扫描已有 transceiver，为已建立的远端轨启动统计 goroutine。
func (m *mediaMonitor) attachExisting(pc *webrtc.PeerConnection) {
	for _, tr := range pc.GetTransceivers() {
		if tr == nil || tr.Receiver() == nil {
			continue
		}
		if track := tr.Receiver().Track(); track != nil {
			m.track(track)
		}
	}
}

// track 为单条远端轨启动 RTP 读取循环，累计包数与能量。
func (m *mediaMonitor) track(tr *webrtc.TrackRemote) {
	go func() {
		for {
			pkt, _, err := tr.ReadRTP()
			if err != nil {
				if err != io.EOF {
					return
				}
				return
			}
			if pkt == nil || len(pkt.Payload) == 0 {
				continue
			}
			m.mu.Lock()
			if tr.Kind() == webrtc.RTPCodecTypeAudio {
				m.audioPkts++
				for _, b := range pkt.Payload {
					d := int64(b) - 255
					if d < 0 {
						d = -d
					}
					m.audioEng += d
				}
			} else if tr.Kind() == webrtc.RTPCodecTypeVideo {
				m.videoPkts++
			}
			m.mu.Unlock()
		}
	}()
}

// wait 额外等待一段时间，确保 hold 期间有足够 RTP 样本。
func (m *mediaMonitor) wait(extra time.Duration) {
	time.Sleep(extra)
}

// summary 输出 E2E 脚本可匹配的 media_rx 摘要行。
func (m *mediaMonitor) summary() string {
	m.mu.Lock()
	defer m.mu.Unlock()
	audioOK := m.audioPkts >= 15 && m.audioEng >= 4000
	videoOK := !m.wantVideo || m.videoPkts >= 1
	ok := audioOK && videoOK
	okStr := "false"
	if ok {
		okStr = "true"
	}
	return fmt.Sprintf("media_rx audio_pkts=%d audio_energy=%d video_pkts=%d ok=%s",
		m.audioPkts, m.audioEng, m.videoPkts, okStr)
}
