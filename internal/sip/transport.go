// transport.go 按配置创建 UDP/TCP/TLS SIP 传输；Windows 回环场景修正绑定地址。
package sip

import (
	"crypto/tls"
	"fmt"
	"strings"

	"github.com/emiago/diago"
	"github.com/emiago/diago/media"
	"github.com/open-switch/open-switch/internal/config"
)

// buildDiagoOptions 构建 diago 传输参数；signalHost 优先于 YAML 中的 external_ip。
func buildDiagoOptions(cfg *config.Config, signalHost string) ([]diago.DiagoOption, error) {
	sipCfg := cfg.SIP
	host, port, err := sipCfg.BindAddr()
	if err != nil {
		return nil, err
	}

	ext := sipCfg.ExternalIP
	if signalHost != "" {
		ext = signalHost
	}

	tr := diago.Transport{
		Transport: strings.ToLower(sipCfg.Transport),
		BindHost:  host,
		BindPort:  port,
		MediaSRTP: sipCfg.MediaSRTPLevel(),
	}

	if ext != "" {
		tr.ExternalHost = ext
		// Windows 上监听 0.0.0.0 时，向 127.0.0.1 发包可能走 Hyper-V 等错误网卡，联调需绑回环。
		if host == "0.0.0.0" && isLoopbackHost(ext) {
			tr.BindHost = ext
		}
	}

	if sipCfg.TLSEnabled {
		cert, err := tls.LoadX509KeyPair(sipCfg.CertFile, sipCfg.KeyFile)
		if err != nil {
			return nil, fmt.Errorf("load tls cert: %w", err)
		}
		tr.TLSConf = &tls.Config{Certificates: []tls.Certificate{cert}}
		if tr.Transport == "udp" {
			tr.Transport = "tcp"
		}
	}

	if sipCfg.MediaSRTPLevel() == 2 && tr.TLSConf != nil {
		tr.MediaDTLSConf = media.DTLSConfig{
			Certificates:     tr.TLSConf.Certificates,
			ServerClientAuth: media.ServerClientAuthNoCert,
		}
	}

	return []diago.DiagoOption{
		diago.WithTransport(tr),
		diago.WithMediaConfig(diago.MediaConfig{Codecs: codecsFromNames(cfg.Codecs)}),
	}, nil
}

// codecsFromNames 将配置中的编解码名称映射为 diago media.Codec；空列表默认 PCMU/PCMA。
func codecsFromNames(names []string) []media.Codec {
	if len(names) == 0 {
		names = []string{"PCMU", "PCMA"}
	}
	var out []media.Codec
	for _, name := range names {
		switch strings.ToUpper(name) {
		case "PCMU", "G711U", "ULAW":
			out = append(out, media.CodecAudioUlaw)
		case "PCMA", "G711A", "ALAW":
			out = append(out, media.CodecAudioAlaw)
		case "OPUS":
			out = append(out, media.CodecAudioOpus)
		}
	}
	if len(out) == 0 {
		out = []media.Codec{media.CodecAudioUlaw, media.CodecAudioAlaw}
	}
	out = append(out, media.CodecTelephoneEvent8000)
	return out
}

// isLoopbackHost 判断是否为本地回环地址（用于 0.0.0.0 监听时的 BindHost 修正）。
func isLoopbackHost(host string) bool {
	switch host {
	case "127.0.0.1", "localhost", "::1":
		return true
	default:
		return false
	}
}
