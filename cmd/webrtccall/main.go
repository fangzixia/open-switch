// webrtccall 是基于 Pion 的真实 WebRTC 客户端，用于 open-switch HTTP API 联调（非单元测试替身）。
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/pion/rtp"
	webrtc "github.com/pion/webrtc/v4"
)

// sdpMsg HTTP API 交换的 SDP 载荷。
type sdpMsg struct {
	Type string `json:"type"`
	SDP  string `json:"sdp"`
}

func main() {
	fs := flag.NewFlagSet("webrtccall", flag.ExitOnError)
	base := fs.String("base", "http://127.0.0.1:8080", "open-switch HTTP 基址")
	mode := fs.String("mode", "wait", "wait|call")
	user := fs.String("user", "alice", "wait 模式下的用户名")
	to := fs.String("to", "bob", "call 模式下的 SIP 被叫")
	video := fs.Bool("video", true, "是否协商 H.264")
	hold := fs.Duration("hold", 6*time.Second, "挂断前保持媒体时长")
	_ = fs.Parse(os.Args[1:])

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pc, offer, err := buildOffer(*video)
	if err != nil {
		fatal(err)
	}
	defer pc.Close()

	var path string
	var body map[string]any
	switch *mode {
	case "wait":
		path = "/api/v1/webrtc/wait"
		body = map[string]any{"user": *user, "sdp": offer}
	case "call":
		path = "/api/v1/webrtc/call"
		body = map[string]any{"to": *to, "sdp": offer}
	default:
		fatal(fmt.Errorf("mode 必须为 wait 或 call"))
	}

	res, err := postJSON(ctx, *base+path, body)
	if err != nil {
		fatal(err)
	}
	callID, _ := res["call_id"].(string)
	ansMap, _ := res["sdp"].(map[string]any)
	ansType, _ := ansMap["type"].(string)
	ansSDP, _ := ansMap["sdp"].(string)
	if callID == "" || ansSDP == "" {
		fatal(fmt.Errorf("响应无效: %v", res))
	}

	if err := applyAnswer(pc, ansType, ansSDP); err != nil {
		fatal(err)
	}

	mon := newMediaMonitor(*video)
	pc.OnTrack(func(tr *webrtc.TrackRemote, _ *webrtc.RTPReceiver) {
		mon.track(tr)
	})
	mon.attachExisting(pc)
	go pumpTone(pc)

	fmt.Printf("call_id=%s ice=%s video=%v\n", callID, pc.ICEConnectionState(), res["video"])
	iceDeadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(iceDeadline) {
		ice := pc.ICEConnectionState()
		conn := pc.ConnectionState()
		if ice == webrtc.ICEConnectionStateConnected || ice == webrtc.ICEConnectionStateCompleted ||
			conn == webrtc.PeerConnectionStateConnected {
			fmt.Printf("media: ICE 已连接 (ice=%s conn=%s)\n", ice, conn)
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	time.Sleep(*hold)
	mon.wait(5 * time.Second)
	mon.attachExisting(pc)
	fmt.Println(mon.summary())

	req, _ := http.NewRequestWithContext(ctx, http.MethodPost, *base+"/api/v1/sessions/"+callID+"/hangup", nil)
	_, _ = http.DefaultClient.Do(req)
	fmt.Println("hangup OK")
}

// buildOffer 创建 PeerConnection、添加本地音/视频轨并生成本地 Offer SDP。
func buildOffer(video bool) (*webrtc.PeerConnection, sdpMsg, error) {
	pc, err := webrtc.NewPeerConnection(webrtc.Configuration{
		ICEServers: []webrtc.ICEServer{{URLs: []string{"stun:stun.l.google.com:19302"}}},
	})
	if err != nil {
		return nil, sdpMsg{}, err
	}

	audio, err := webrtc.NewTrackLocalStaticRTP(
		webrtc.RTPCodecCapability{MimeType: webrtc.MimeTypePCMU},
		"audio", "test-audio",
	)
	if err != nil {
		_ = pc.Close()
		return nil, sdpMsg{}, err
	}
	if _, err = pc.AddTrack(audio); err != nil {
		_ = pc.Close()
		return nil, sdpMsg{}, err
	}

	if video {
		vid, err := webrtc.NewTrackLocalStaticRTP(
			webrtc.RTPCodecCapability{
				MimeType:    webrtc.MimeTypeH264,
				ClockRate:   90000,
				SDPFmtpLine: "level-asymmetry-allowed=1;packetization-mode=1;profile-level-id=42e01f",
			},
			"video", "test-video",
		)
		if err != nil {
			_ = pc.Close()
			return nil, sdpMsg{}, err
		}
		if _, err = pc.AddTrack(vid); err != nil {
			_ = pc.Close()
			return nil, sdpMsg{}, err
		}
	}

	offer, err := pc.CreateOffer(nil)
	if err != nil {
		_ = pc.Close()
		return nil, sdpMsg{}, err
	}
	if err := pc.SetLocalDescription(offer); err != nil {
		_ = pc.Close()
		return nil, sdpMsg{}, err
	}
	<-webrtc.GatheringCompletePromise(pc)
	ld := pc.LocalDescription()
	return pc, sdpMsg{Type: ld.Type.String(), SDP: ld.SDP}, nil
}

// applyAnswer 将服务端返回的 SDP 设为远端描述。
func applyAnswer(pc *webrtc.PeerConnection, typ, sdp string) error {
	sdpType := webrtc.SDPTypeAnswer
	if typ == "offer" {
		sdpType = webrtc.SDPTypeOffer
	}
	return pc.SetRemoteDescription(webrtc.SessionDescription{
		Type: sdpType,
		SDP:  sdp,
	})
}

// postJSON 向 open-switch HTTP API 发送 JSON POST 并解析响应。
func postJSON(ctx context.Context, url string, body any) (map[string]any, error) {
	b, _ := json.Marshal(body)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(b))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 90 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(resp.Body)
	if resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// pumpTone 持续发送 440Hz PCMU 测试音，使桥接后的 SIP 腿收到真实 RTP（非静音）。
func pumpTone(pc *webrtc.PeerConnection) {
	senders := pc.GetSenders()
	if len(senders) == 0 {
		return
	}
	var audio *webrtc.TrackLocalStaticRTP
	for _, s := range senders {
		if tr, ok := s.Track().(*webrtc.TrackLocalStaticRTP); ok && tr.Kind() == webrtc.RTPCodecTypeAudio {
			audio = tr
			break
		}
	}
	if audio == nil {
		return
	}
	ticker := time.NewTicker(20 * time.Millisecond)
	defer ticker.Stop()
	var seq uint16
	var ts uint32
	phase := 0.0
	step := 2 * 3.14159265 * 440.0 / 8000.0
	payload := make([]byte, 160)
	for range ticker.C {
		if pc.ConnectionState() == webrtc.PeerConnectionStateClosed {
			return
		}
		for i := 0; i < 160; i++ {
			sample := int16(12000 * sinApprox(phase))
			phase += step
			payload[i] = linearToUlaw(sample)
		}
		pkt := rtp.Packet{
			Header: rtp.Header{
				Version:        2,
				PayloadType:    0,
				SequenceNumber: seq,
				Timestamp:      ts,
			},
			Payload: payload,
		}
		seq++
		ts += 160
		raw, _ := pkt.Marshal()
		_, _ = audio.Write(raw)
	}
}

// sinApprox 泰勒展开近似 sin，用于生成测试音。
func sinApprox(x float64) float64 {
	x = x - float64(int(x/(2*3.14159265)))*2*3.14159265
	if x > 3.14159265 {
		x -= 2 * 3.14159265
	}
	x2 := x * x
	return x * (1 - x2/6 + x2*x2/120)
}

// linearToUlaw 将 16 位线性 PCM 样本编码为 G.711 μ-law 字节。
func linearToUlaw(sample int16) byte {
	const bias = 0x84
	sign := (sample >> 8) & 0x80
	if sign != 0 {
		sample = -sample
	}
	if sample > 0x7FFF {
		sample = 0x7FFF
	}
	sample += bias
	exponent := 7
	for expMask := int16(0x4000); exponent > 0; exponent-- {
		if sample&expMask != 0 {
			break
		}
		expMask >>= 1
	}
	mantissa := (sample >> (exponent + 3)) & 0x0F
	ulaw := byte(^uint8(byte(sign) | byte(exponent<<4) | byte(mantissa)))
	return ulaw
}

func fatal(err error) {
	fmt.Fprintf(os.Stderr, "webrtccall: %v\n", err)
	os.Exit(1)
}
