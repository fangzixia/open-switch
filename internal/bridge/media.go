// Package bridge 在 WebRTC 与 SIP（diago）对话之间转发 RTP 媒体。
package bridge

import (
	"context"
	"errors"
	"github.com/emiago/diago"
	"github.com/emiago/diago/media"
	"github.com/pion/rtp"
	pion "github.com/pion/webrtc/v4"
	"io"
	"log/slog"
)

// WebRTCMedia 桥接所需的 WebRTC 本地/远端音轨（视频轨可选，SIP 侧仅音频）。
type WebRTCMedia struct {
	AudioOut *pion.TrackLocalStaticRTP
	AudioIn  *pion.TrackRemote
	VideoOut *pion.TrackLocalStaticRTP
	VideoIn  *pion.TrackRemote
}

// ProxyWebRTCToSIP 在 WebRTC 与 SIP 对话之间双向转发音频 RTP。
func ProxyWebRTCToSIP(ctx context.Context, dialog diago.DialogSession, wrtc WebRTCMedia, logger *slog.Logger) error {
	if wrtc.AudioOut == nil || wrtc.AudioIn == nil {
		return errors.New("audio tracks required")
	}
	if err := proxyAudioRTP(ctx, dialog, wrtc.AudioOut, wrtc.AudioIn, logger); err != nil && !errors.Is(err, context.Canceled) {
		return err
	}
	// diago SIP 会话仅单 m=audio；H.264 仅在 WebRTC 腿协商，不经 SIP 送出。
	return nil
}

// proxyAudioRTP 双向转发：WebRTC 入向 → SIP 写出，SIP 读入 → WebRTC 本地轨。
func proxyAudioRTP(
	ctx context.Context,
	dialog diago.DialogSession,
	outbound *pion.TrackLocalStaticRTP,
	inbound *pion.TrackRemote,
	logger *slog.Logger,
) error {
	dm := dialog.Media()
	reader := dm.RTPPacketReader
	writer := dm.RTPPacketWriter
	if reader == nil || writer == nil {
		return errors.New("sip rtp not ready")
	}

	errCh := make(chan error, 2)

	// WebRTC → SIP：浏览器麦克风 RTP 写入 diago 对话。
	go func() {
		for {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			default:
			}
			pkt, _, err := inbound.ReadRTP()
			if err != nil {
				if errors.Is(err, io.EOF) {
					errCh <- nil
					return
				}
				errCh <- err
				return
			}
			if err := writer.Writer().WriteRTP(pkt); err != nil {
				errCh <- err
				return
			}
		}
	}()

	// SIP → WebRTC：交换机侧 RTP 封装后写入本地 outbound 轨。
	go func() {
		buf := make([]byte, media.RTPBufSize)
		pkt := &rtp.Packet{}
		rtpReader := reader.Reader()
		for {
			select {
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			default:
			}
			_, err := rtpReader.ReadRTP(buf, pkt)
			if err != nil {
				if errors.Is(err, io.EOF) {
					errCh <- nil
					return
				}
				errCh <- err
				return
			}
			raw, err := pkt.Marshal()
			if err != nil {
				errCh <- err
				return
			}
			if _, err := outbound.Write(raw); err != nil {
				errCh <- err
				return
			}
		}
	}()

	var first error
	// 等待两个转发 goroutine 之一结束（或均结束）。
	for i := 0; i < 2; i++ {
		if err := <-errCh; err != nil && !errors.Is(err, context.Canceled) {
			if first == nil {
				first = err
			}
			logger.Debug("rtp proxy leg ended", "error", err)
		}
	}
	return first
}
