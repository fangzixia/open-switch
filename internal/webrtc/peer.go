// peer.go 创建 Pion PeerConnection 及本地音视频轨。
package webrtc

import (
	"fmt"

	"github.com/open-switch/open-switch/internal/config"
	pion "github.com/pion/webrtc/v4"
)

// sdpMessage HTTP API 中交换的 SDP 载荷（与浏览器 RTCSessionDescription 对应）。
type sdpMessage struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

// peerTracks 新建 PeerConnection 时附带的本地出站音/视频轨。
type peerTracks struct {
	pc       *pion.PeerConnection
	audioOut *pion.TrackLocalStaticRTP
	videoOut *pion.TrackLocalStaticRTP
}

// newPeerConnection 按配置创建 Pion 对等连接，并添加 PCMU 音频轨；video 为 true 时再协商 H.264。
func newPeerConnection(cfg config.WebRTCConfig, video bool) (*peerTracks, error) {
	servers := make([]pion.ICEServer, 0, len(cfg.STUNURLs))
	for _, u := range cfg.STUNURLs {
		servers = append(servers, pion.ICEServer{URLs: []string{u}})
	}

	api := pion.NewAPI()
	pc, err := api.NewPeerConnection(pion.Configuration{ICEServers: servers})
	if err != nil {
		return nil, err
	}

	audio, err := pion.NewTrackLocalStaticRTP(
		pion.RTPCodecCapability{MimeType: pion.MimeTypePCMU},
		"audio", "openswitch-audio",
	)
	if err != nil {
		_ = pc.Close()
		return nil, err
	}
	if _, err = pc.AddTrack(audio); err != nil {
		_ = pc.Close()
		return nil, err
	}

	pt := &peerTracks{pc: pc, audioOut: audio}

	if video {
		videoTrack, err := pion.NewTrackLocalStaticRTP(
			pion.RTPCodecCapability{
				MimeType:    pion.MimeTypeH264,
				ClockRate:   90000,
				SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
			},
			"video", "openswitch-video",
		)
		if err != nil {
			_ = pc.Close()
			return nil, err
		}
		if _, err = pc.AddTrack(videoTrack); err != nil {
			_ = pc.Close()
			return nil, err
		}
		pt.videoOut = videoTrack
	}

	return pt, nil
}

// negotiate 应用远端 Offer、生成本地 Answer，并阻塞至 ICE 候选收集完成后再返回 SDP。
func negotiate(pc *pion.PeerConnection, offer sdpMessage) (sdpMessage, error) {
	if offer.Type != pion.SDPTypeOffer.String() {
		return sdpMessage{}, fmt.Errorf("expected offer, got %s", offer.Type)
	}
	if err := pc.SetRemoteDescription(pion.SessionDescription{
		Type: pion.SDPTypeOffer,
		SDP:  offer.SDP,
	}); err != nil {
		return sdpMessage{}, err
	}

	answer, err := pc.CreateAnswer(nil)
	if err != nil {
		return sdpMessage{}, err
	}
	if err := pc.SetLocalDescription(answer); err != nil {
		return sdpMessage{}, err
	}

	gather := pion.GatheringCompletePromise(pc)
	<-gather

	local := pc.LocalDescription()
	return sdpMessage{Type: local.Type.String(), SDP: local.SDP}, nil
}
