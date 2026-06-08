// bridge.go 定义占位媒体桥；RTP 互通见 media.go。
package bridge

import "log/slog"

// MediaBridge 两路 RTP 媒体桥（预留，阶段 3 占位实现）
// MediaBridge 两路 RTP 媒体桥（预留，阶段 3 占位实现）。
type MediaBridge struct {
	logger *slog.Logger
}

// NewMediaBridge 创建媒体桥实例。
func NewMediaBridge(logger *slog.Logger) *MediaBridge {
	return &MediaBridge{logger: logger}
}
