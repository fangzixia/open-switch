// bridge.go 会话内两腿媒体桥接记录。
package core

// Bridge 表示会话内两条呼叫腿之间的媒体桥接关系。
type Bridge struct {
	SessionID string // 所属会话 ID
	LegA      string // 腿 A 的 ID
	LegB      string // 腿 B 的 ID
	Active    bool   // 桥接是否仍有效
}

// NewBridge 创建处于激活状态的桥接记录。
func NewBridge(sessionID, legA, legB string) *Bridge {
	return &Bridge{
		SessionID: sessionID,
		LegA:      legA,
		LegB:      legB,
		Active:    true,
	}
}
