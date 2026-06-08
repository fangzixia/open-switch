# 阶段 4 & 5 说明

## 阶段 4：视频（H.264）

- 配置 `video.enabled: true` 后，WebRTC 协商 **PCMU + H.264**。
- 浏览器 Demo（`/demo/`）启用摄像头本地预览与远端视频元素。
- **SIP 腿仍为音频**（diago 当前仅单 `m=audio` 会话）；视频仅在 WebRTC 侧协商，跨 SIP 时对方仅听到音频。
- PLI 关键帧请求：通话期间每 3s 向对端 WebRTC 发送 `PictureLossIndication`。

### 限制

- SIP↔SIP 视频需 diago 多 `m=video` 支持，暂未实现。
- 生产环境建议增加 TURN。

## 阶段 5：运营能力

### Dialplan

配置文件：`configs/dialplan.yaml`（`dialplan.file` 可改）

| action | 含义 |
|--------|------|
| `webrtc` | 被叫 `webrtc:用户` → 转等待中的浏览器 |
| `bridge` | 默认：SIP B2B 桥接到被叫 |
| `hangup` | 拒绝（如 `to: "0000"`） |

### CDR

- `cdr.enabled: true`
- 优先 PostgreSQL（`cdr.dsn` 或 `database.dsn`）
- 无 DB 时写入 `data/cdr.jsonl`
- 表结构见 `internal/cdr/writer.go` 自动迁移

### 录音

- `recording.enabled: true` 时，SIP 桥接建立后为每通呼叫创建 `data/recordings/<call_id>_*.rtp` 占位文件（RTP 捕获扩展点）。

### 限流

- `rate_limit.max_concurrent`：最大并发呼叫
- `rate_limit.max_cps`：每秒新建呼叫令牌桶
- 作用于 `/api/v1/webrtc/*`、`/api/v1/calls/originate` 等 POST

### HTTP API 扩展

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/api/v1/sessions` | 列表 + 活跃数 |
| GET | `/api/v1/sessions/{id}` | 单通详情 |
| POST | `/api/v1/calls/originate` | SIP 外呼 `{"from","to"}` |
| POST | `/api/v1/sessions/{id}/hangup` | 挂断 |
