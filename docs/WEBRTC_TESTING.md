# WebRTC 阶段 3 联调说明

## 启动

```powershell
.\bin\openswitch.exe -config configs\config.yaml
```

浏览器打开：http://127.0.0.1:8080/demo/

确认 `configs/config.yaml` 中 `webrtc.enabled: true`。

## 场景 A：SIP 呼叫浏览器（推荐先测）

1. 浏览器点击 **注册等待**，用户填 `alice`。
2. 日志出现 `SIP dial: sip:webrtc:alice@...`。
3. 软电话（Linphone / gophone）拨打：`sip:webrtc:alice@127.0.0.1`（或你的服务器 IP）。
4. 浏览器应听到对方声音，对方听到浏览器麦克风。

## 场景 B：浏览器呼叫 SIP 分机

1. 另一终端注册 SIP 用户 `bob`（见 [SIP_TESTING.md](SIP_TESTING.md)）。
2. 浏览器 **呼叫 SIP**，被叫填 `bob`。
3. `bob` 振铃接听后双向通话。

## API

| 方法 | 路径 | 说明 |
|------|------|------|
| POST | `/api/v1/webrtc/wait` | body: `{"user","sdp"}` 注册等待 |
| POST | `/api/v1/webrtc/call` | body: `{"to","sdp"}` 浏览器主叫 SIP |
| POST | `/api/v1/sessions/{id}/hangup` | 挂断 |

SDP 为 `{ "type": "offer", "sdp": "..." }`，应答同结构。

## 媒体说明

- WebRTC 与 SIP 桥接使用 **PCMU (G.711 μ-law)**，与默认 SIP 编解码一致。
- diago `Bridge` 不支持转码；跨协议桥使用 `internal/bridge` RTP 转发。
- 生产环境请配置 `TURN`（当前仅 STUN，复杂 NAT 可能失败）。

## 配置

```yaml
webrtc:
  enabled: true
  stun_urls:
    - stun:stun.l.google.com:19302
  wait_alias: "webrtc:"   # SIP 被叫 webrtc:alice → 等待中的 alice
```
