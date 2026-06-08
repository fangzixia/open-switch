// Package events 定义与 FreeSWITCH 风格对齐的信道事件名与载荷，便于未来 ESL 兼容。
package events

// 信道生命周期事件名常量。
const (
	ChannelCreate = "CHANNEL_CREATE"
	ChannelAnswer = "CHANNEL_ANSWER"
	ChannelHangup = "CHANNEL_HANGUP"
	ChannelBridge = "CHANNEL_BRIDGE"
)

// Event 通用事件信封，可携带任意字符串字段扩展。
type Event struct {
	Name      string            `json:"name"`
	CallID    string            `json:"call_id"`
	LegID     string            `json:"leg_id,omitempty"`
	Timestamp int64             `json:"ts"`
	Fields    map[string]string `json:"fields,omitempty"`
}
