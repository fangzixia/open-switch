// Package media 定义媒体编解码常量；SRTP 等能力在后续阶段扩展。
package media

// 常用音频编解码名称（与 SDP 协商一致）。
const (
	CodecPCMU = "PCMU"
	CodecPCMA = "PCMA"
	CodecOpus = "opus"
)
