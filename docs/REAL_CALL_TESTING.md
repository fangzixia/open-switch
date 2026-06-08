# 真实音视频通话联调（非单元测试）

使用真实 SIP/WebRTC 客户端与运行中的 `openswitch` 做端到端验证。

## 前置

```powershell
cd E:\AI\open-switch
go build -o bin/openswitch.exe ./cmd/openswitch
go build -o bin/sipcall.exe ./cmd/sipcall
go build -o bin/webrtccall.exe ./cmd/webrtccall

.\bin\openswitch.exe -config configs\config.yaml
```

确认 `webrtc.enabled: true`、`video.enabled: true`。

## 一键联调

```powershell
powershell -File scripts\run-real-call-tests.ps1
```

报告输出：`docs/REAL_CALL_TEST_REPORT.md`

## 工具说明

| 工具 | 类型 | 用途 |
|------|------|------|
| `sipcall` | 真实 SIP（diago） | `peer` 注册+被叫、`dial` 主叫 |
| `webrtccall` | 真实 WebRTC（pion） | `wait` / `call` 调用 HTTP API |
| 浏览器 `/demo/` | 真实 WebRTC | 人工音视频（见 WEBRTC_TESTING.md） |

### 场景 1：SIP 音频桥接（alice → bob）

终端 A（被叫 bob）：

```powershell
.\bin\sipcall.exe peer -user bob -pass bob -listen 127.0.0.1:5090 -proxy 127.0.0.1:5060 -duration 60s
```

终端 B（主叫 alice）：

```powershell
.\bin\sipcall.exe dial -from alice -pass alice -to bob -proxy 127.0.0.1:5060 -duration 10s
```

### 场景 2：WebRTC 等待 + SIP 入局（含视频协商）

终端 A：

```powershell
.\bin\webrtccall.exe -mode wait -user alice -video -hold 30s
```

终端 B：

```powershell
.\bin\sipcall.exe dial -from bob -pass bob -to webrtc:alice -proxy 127.0.0.1:5060 -duration 10s
```

### 场景 3：WebRTC 主叫 SIP

终端 A（bob 同场景 1）。终端 B：

```powershell
.\bin\webrtccall.exe -mode call -to bob -video -hold 15s
```

### 浏览器人工验收（推荐听/看）

1. 打开 http://127.0.0.1:8080/demo/
2. 点击「注册等待」，用户 `alice`
3. 另一路 `sipcall dial ... -to webrtc:alice` 或 Linphone 拨打 `sip:webrtc:alice@127.0.0.1`

## 常见问题

- **Windows UDP 绑定**：`sipcall` 使用 `127.0.0.1`，勿用 `0.0.0.0` 以免选到虚拟网卡。
- **bob 无振铃**：须用 `sipcall peer`（同端口注册+应答），勿分开 `register` 与 `answer`。
- **gophone**：官方未提供 Windows 二进制，可用 Docker `emiago/gophone` 或本仓库 `sipcall`。
