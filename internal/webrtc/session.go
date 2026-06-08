// session.go 单路 WebRTC 对等端生命周期与媒体轨就绪等待。
package webrtc

import (
	"context"
	"sync"

	"github.com/open-switch/open-switch/internal/bridge"
	pion "github.com/pion/webrtc/v4"
)

// peerSession 单个 WebRTC 对等端状态，与核心会话控制器中的腿对应。
type peerSession struct {
	callID     string
	user       string
	legID      string
	pc         *pion.PeerConnection
	audioOut   *pion.TrackLocalStaticRTP // 发往浏览器的本地音频轨
	audioIn    *pion.TrackRemote         // 浏览器上送的远端音频轨
	videoOut   *pion.TrackLocalStaticRTP
	videoIn    *pion.TrackRemote
	hasVideo   bool
	cancel     context.CancelFunc
	audioReady chan struct{} // 首次收到 audioIn 时关闭
	videoReady chan struct{}
	audioOnce  sync.Once
	videoOnce  sync.Once

	mu sync.Mutex
}

// close 取消关联上下文并关闭 PeerConnection（幂等）。
func (p *peerSession) close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.cancel != nil {
		p.cancel()
	}
	if p.pc != nil {
		_ = p.pc.Close()
		p.pc = nil
	}
}

// bindOnTrack 注册 OnTrack：首次收到远端音/视频轨时写入 audioIn/videoIn 并关闭就绪 channel。
func (p *peerSession) bindOnTrack() {
	if p.audioReady == nil {
		p.audioReady = make(chan struct{})
	}
	if p.hasVideo && p.videoReady == nil {
		p.videoReady = make(chan struct{})
	}
	p.pc.OnTrack(func(tr *pion.TrackRemote, _ *pion.RTPReceiver) {
		p.mu.Lock()
		defer p.mu.Unlock()
		switch tr.Kind() {
		case pion.RTPCodecTypeAudio:
			if p.audioIn == nil {
				p.audioIn = tr
				p.audioOnce.Do(func() { close(p.audioReady) })
			}
		case pion.RTPCodecTypeVideo:
			if p.hasVideo && p.videoIn == nil {
				p.videoIn = tr
				p.videoOnce.Do(func() { close(p.videoReady) })
			}
		}
	})
}

// waitMedia 阻塞直到音频轨就绪；启用视频时还需等待视频轨（wait 注册场景用）。
func (p *peerSession) waitMedia(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-p.audioReady:
	}
	if p.hasVideo && p.videoReady != nil {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-p.videoReady:
		}
	}
	return nil
}

// media 导出当前会话音/视频轨快照，供 bridge.ProxyWebRTCToSIP 使用。
func (p *peerSession) media() bridge.WebRTCMedia {
	return bridge.WebRTCMedia{
		AudioOut: p.audioOut,
		AudioIn:  p.audioIn,
		VideoOut: p.videoOut,
		VideoIn:  p.videoIn,
	}
}
