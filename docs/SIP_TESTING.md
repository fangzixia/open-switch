# SIP 阶段 2 联调说明

## 启动

```powershell
cd E:\AI\open-switch
go build -o bin/openswitch.exe ./cmd/openswitch
.\bin\openswitch.exe -config configs\config.yaml
```

默认监听 `0.0.0.0:5060`（UDP），Digest 用户见 `configs/config.example.yaml`。

## 两方互拨（桥接模式）

open-switch 对入局 INVITE 的行为：

1. `100 Trying` / `180 Ringing`
2. 应答入局腿并创建 **diago Bridge**
3. 向被叫（`To` 头域用户）发起 `InviteBridge`
4. 媒体在 open-switch 上 RTP 代理（同 codec，无转码）

### 使用 gophone（推荐）

终端 A（注册 alice）：

```text
gophone register -username alice -password alice sip:alice@127.0.0.1
```

终端 B（注册 bob，并作为被叫等待）：

```text
gophone register -username bob -password bob sip:bob@127.0.0.1
gophone answer -l 127.0.0.1:5090
```

终端 A 拨打 bob：

```text
gophone dial sip:bob@127.0.0.1
```

> 若 bob 已 REGISTER，open-switch 会使用 Contact 作为出局路由；否则回退为 `sip:bob@<external_ip>:5060`。

### 使用 Linphone

1. 账户 A：`alice` / 密码 `alice`，域名 `127.0.0.1`，代理 `127.0.0.1:5060`
2. 账户 B：`bob` / 密码 `bob`，同上
3. A 拨打 `sip:bob@127.0.0.1`

## TLS / SRTP

`config.yaml` 示例：

```yaml
sip:
  transport: tcp
  tls_enabled: true
  cert_file: certs/server.crt
  key_file: certs/server.key
  srtp_mode: sdes   # 或 dtls（需证书，参见 diago dtls 示例）
```

## 抓包

```text
SIP_DEBUG=1 LOG_LEVEL=debug .\bin\openswitch.exe -config configs\config.yaml
```

Wireshark 过滤：`sip || rtp`
