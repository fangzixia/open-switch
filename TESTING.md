# 完整流程测试指南（软电话）

本文描述使用 **SIP 软电话 + 浏览器 WebRTC Demo** 进行的端到端通话流程测试：从环境搭建、分机配置，到 SIP 互拨、SIP↔WebRTC 桥接的全链路人工验收。

推荐软电话：**Linphone Desktop**（Windows / macOS / Linux）。同一台 PC 上测两方 SIP 时，可再装 **MicroSIP**（或 Zoiper）作为第二个客户端。

---

## 测试覆盖的流程

| 编号 | 流程 | SIP 侧 | WebRTC 侧 | 验证点 |
|------|------|--------|-----------|--------|
| F1 | SIP 音频桥接 | alice → bob（两个软电话） | — | 注册、振铃、双向语音 |
| F2 | SIP → WebRTC | bob 软电话主叫 | 浏览器 `/demo/` 等待 | 跨协议通话、可选视频 |
| F3 | WebRTC → SIP | bob 软电话被叫 | 浏览器 `/demo/` 主叫 | 出局 INVITE、接听、语音 |
| F4 | 全链路人工验收 | 软电话 | 浏览器 | 听感、麦克风、摄像头 |

```mermaid
sequenceDiagram
  participant SP as SIP软电话
  participant OS as open-switch
  participant BR as 浏览器Demo

  Note over SP,BR: F1 SIP → SIP
  SP->>OS: alice 拨打 bob
  OS->>SP: InviteBridge → bob
  SP-->>OS: 200 OK + RTP

  Note over SP,BR: F2 SIP → WebRTC
  BR->>OS: 注册等待 alice
  SP->>OS: bob 拨打 webrtc:alice
  OS-->>BR: SDP Answer + 媒体

  Note over SP,BR: F3 WebRTC → SIP
  SP->>OS: bob 已注册在线
  BR->>OS: 呼叫 SIP bob
  OS->>SP: INVITE bob
```

---

## 第一步：环境准备

### 1.1 依赖

| 组件 | 用途 |
|------|------|
| Go 1.21+ | 编译 `openswitch` |
| PostgreSQL | 分机、Dialplan、CDR 等 |
| Linphone Desktop | 主 SIP 软电话（[官网下载](https://www.linphone.org/releases/)） |
| MicroSIP（可选） | 同一 PC 上第二个 SIP 客户端，用于 F1 双账户同时在线 |
| Chrome / Edge | 打开 WebRTC Demo |

### 1.2 配置文件

```powershell
cd <项目根目录>
copy configs\config.example.yaml configs\config.yaml
```

编辑 `configs/config.yaml`，至少确认：

```yaml
http:
  listen: ":8080"

webrtc:
  enabled: true

video:
  enabled: true

sip:
  listen: "0.0.0.0:5060"
  transport: udp

database:
  dsn: "postgres://openswitch:openswitch@127.0.0.1:5432/openswitch?sslmode=disable"
```

### 1.3 构建并初始化分机

```powershell
make build
# 仅需 bin/openswitch.exe
```

在 PostgreSQL 就绪后执行（首次或数据清空后）：

```powershell
powershell -File scripts\setup-cli-demo.ps1
```

将创建分机 `alice` / `bob`（密码与用户名相同）、Dialplan（`webrtc:` → WebRTC，其余 → bridge）、`sip.external_ip = 127.0.0.1`。

验证：

```powershell
.\bin\openswitch.exe extension list --config configs\config.yaml
.\bin\openswitch.exe dialplan rule list --config configs\config.yaml
```

### 1.4 启动 open-switch

**保持运行的终端：**

```powershell
.\bin\openswitch.exe run -config configs\config.yaml
```

另开终端：

```powershell
curl http://127.0.0.1:8080/healthz
# 期望：200 OK
```

---

## 第二步：软电话详细配置

以下以 **Linphone** 为主说明；MicroSIP 字段名略有不同，参数值相同。

### 2.1 通用 SIP 参数

open-switch 与本机联调时使用：

| 参数 | 值 |
|------|-----|
| SIP 服务器 / 域名 | `127.0.0.1` |
| 代理 / 出站代理 | `127.0.0.1:5060` |
| 传输 | **UDP**（与 `config.yaml` 中 `sip.transport` 一致） |
| 认证 | Digest |
| 编解码（优先） | **PCMU (G.711 μ-law)**，可选 PCMA；关闭 OPUS 等以免协商不一致 |

### 2.2 Linphone：账户 alice

1. 打开 Linphone → **设置** → **SIP 账户** → **添加账户**（或使用助手）。
2. 填写：
   - **用户名**：`alice`
   - **密码**：`alice`
   - **域名 / SIP 域**：`127.0.0.1`
   - **传输**：UDP
3. 高级 / 网络（若有）：
   - 代理服务器：`127.0.0.1:5060`
   - 关闭「随机 SIP 端口」若导致注册异常（保持默认 UDP 5060 出站即可）
4. 保存后观察状态为 **已注册 / Registered**（绿色）。

若注册失败，见本文末尾「常见问题」。

### 2.3 Linphone：账户 bob

重复 2.2，用户名 / 密码改为 `bob`。

**同一台 PC 测 F1 时**：Linphone 通常只能方便地保持一个账户在线。请任选其一：

- **推荐**：Linphone 登录 `alice`，MicroSIP 登录 `bob`（见 2.4）
- 使用 **两台设备**（笔记本 + 手机 Linphone）
- 两台 PC

### 2.4 MicroSIP：账户 bob（可选，与 Linphone alice 配对）

1. 下载安装 [MicroSIP](https://www.microsip.org/)。
2. **账户** → 添加：
   - **账户名**：bob
   - **SIP 服务器**：`127.0.0.1`
   - **用户名**：`bob`
   - **域名**：`127.0.0.1`
   - **登录 / 密码**：`bob`
   - **传输**：UDP
3. 保存后右下角或账户列表显示 **在线**。

### 2.5 注册状态检查

| 检查项 | 期望 |
|--------|------|
| 软电话界面 | 显示 Registered / 在线 |
| open-switch 日志 | 出现 REGISTER 成功相关日志 |
| 分机未禁用 | `openswitch extension list` 中 alice、bob 为启用 |

两个账户 **同时在线** 后再进行 F1。

### 2.6 浏览器 WebRTC Demo

地址：http://127.0.0.1:8080/demo/

首次打开时允许 **麦克风、摄像头** 权限。页面按钮：

| 按钮 | 作用 |
|------|------|
| **注册等待** | 作为 WebRTC 被叫，等待 SIP 拨打 `webrtc:用户@主机` |
| **呼叫 SIP** | 浏览器主叫，被叫填 SIP 分机（如 `bob`） |
| **挂断** | 结束当前 WebRTC 会话 |

---

## 第三步：分场景完整流程

**前提**：open-switch 已启动，分机已创建，软电话已按场景要求注册。

---

### 场景 F1：SIP 音频桥接（alice → bob）

**角色**

| 角色 | 客户端 | 账户 |
|------|--------|------|
| 主叫 | Linphone（alice） | alice |
| 被叫 | MicroSIP 或第二台设备（bob） | bob |

**操作步骤**

1. 确认 bob 软电话 **已注册且在线**（不要仅保存账户不登录）。
2. 在 alice 软电话中发起呼叫，拨号 URI 任选其一：
   - `bob`
   - `sip:bob@127.0.0.1`
   - `sip:bob@127.0.0.1:5060`
3. bob 侧应 **振铃**；点击接听。
4. 双方对着麦克风说话，确认 **双向都能听到**。
5. 任一侧挂断。

**验收清单**

- [ ] bob 在 alice 拨号前已注册
- [ ] bob 有振铃
- [ ] 接听后通话计时开始
- [ ] 双向语音清晰、无明显单通
- [ ] 挂断后软电话回到空闲；`curl http://127.0.0.1:8080/api/v1/sessions` 中 `active` 为 0

**信令路径**：alice INVITE → open-switch → 向 bob Contact 发起 InviteBridge → RTP 在交换机桥接（PCMU，无转码）。

---

### 场景 F2：SIP 呼叫 WebRTC（bob → 浏览器 alice）

**角色**

| 角色 | 客户端 |
|------|--------|
| WebRTC 被叫 | 浏览器 Demo，用户 `alice` |
| SIP 主叫 | bob 软电话 |

**操作步骤**

1. 浏览器打开 http://127.0.0.1:8080/demo/
2. 「本端用户」保持 `alice`，点击 **注册等待**。
3. 页面日志出现类似 `call_id=...` 或 `ice: connected` 前的等待状态；open-switch 日志有 WebRTC wait。
4. bob 软电话拨打（**必须带 `webrtc:` 前缀**）：
   - `webrtc:alice`
   - 或 `sip:webrtc:alice@127.0.0.1`
5. 浏览器应自动建立通话：本地预览 + 远端视频/音频。
6. 双向说话，确认浏览器与软电话 **互相能听到**。
7. 浏览器点 **挂断**，或软电话挂断。

**验收清单**

- [ ] 必须先「注册等待」，再拨 SIP；顺序反了会失败
- [ ] 浏览器日志有 `ice: connected`
- [ ] 能听到对方声音；对方能听到浏览器麦克风
- [ ] 若启用视频，浏览器能看到远端（SIP 侧一般为音频，视频主要在浏览器链路）

**Dialplan**：被叫 `webrtc:alice` 匹配前缀 `webrtc:` → 路由到等待中的 WebRTC 会话。

---

### 场景 F3：WebRTC 主叫 SIP（浏览器 → bob）

**角色**

| 角色 | 客户端 |
|------|--------|
| SIP 被叫 | bob 软电话（已注册） |
| WebRTC 主叫 | 浏览器 Demo |

**操作步骤**

1. bob 软电话 **注册并保持在线**。
2. 浏览器打开 http://127.0.0.1:8080/demo/
3. 「SIP 被叫」填 `bob`，点击 **呼叫 SIP**。
4. bob 软电话 **振铃**；接听。
5. 双向说话，确认语音正常。
6. 浏览器 **挂断** 或 bob 挂断。

**验收清单**

- [ ] bob 振铃并接听
- [ ] 浏览器与 bob 双向语音
- [ ] 挂断后会话结束，无残留振铃

---

### 场景 F4：全链路人工验收（推荐最后执行）

按顺序做一遍，确认整体可用：

| 顺序 | 场景 | 简要操作 |
|------|------|----------|
| 1 | F1 | alice 软电话 → bob 软电话 |
| 2 | F2 | 浏览器等待 alice ← bob 拨打 `webrtc:alice` |
| 3 | F3 | 浏览器呼叫 bob → bob 软电话接听 |

额外建议：

- 通话 30 秒以上，观察是否断线
- 检查 `data\cdr.jsonl` 是否新增话单
- 需要视频时确认浏览器摄像头指示灯与画面正常

---

## 第四步：通话后数据验证

```powershell
# 活跃会话（通话中应 >= 1，结束后为 0）
curl http://127.0.0.1:8080/api/v1/sessions

# CDR
type data\cdr.jsonl

# 指标（可选）
curl http://127.0.0.1:8080/metrics
```

open-switch 终端日志中，一次完整呼叫通常包含：`CHANNEL_CREATE` → `CHANNEL_ANSWER` → `CHANNEL_BRIDGE` → `CHANNEL_HANGUP`（JSON slog）。

抓包（可选）：Wireshark 过滤 `sip || rtp`。

---

## 第五步：其他软电话与 TLS

### MicroSIP / Zoiper / 话机

字段与 2.1 表一致即可：服务器 `127.0.0.1:5060`，用户名密码与 CLI 中分机一致，UDP + PCMU。

### TLS / SRTP（进阶）

若 `config.yaml` 开启 TLS/SRTP，软电话须同步开启并导入证书策略，详见 [docs/SIP_TESTING.md](docs/SIP_TESTING.md)。

---

## 常见问题

| 现象 | 处理 |
|------|------|
| 软电话无法注册 | 确认 `openswitch run` 在跑；端口 5060 未被占用；用户名密码与 `extension list` 一致 |
| 403 / 401 认证失败 | 重跑 `setup-cli-demo.ps1` 或 `openswitch extension set-password` |
| 能注册但 bob 无振铃 | bob 必须 **在线注册**；检查是否拨错号码；看 open-switch 日志是否有 INVITE |
| 拨号格式不确定 | 优先试 `sip:bob@127.0.0.1`；WebRTC 场景必须 `webrtc:alice` 或 `sip:webrtc:alice@127.0.0.1` |
| 有振铃无声音（单通） | 软电话编解码勾选 PCMU/PCMA；Windows 检查默认麦克风/扬声器；防火墙放行 UDP |
| `webrtc:alice` 失败 | 浏览器 **先** 点「注册等待」；确认 Dialplan 含 `webrtc:` 规则；`webrtc.enabled: true` |
| 浏览器无 ICE / 无媒体 | 允许摄像头麦克风；本机 localhost 一般无需 TURN；跨网段需配置 STUN/TURN |
| 同一 PC 两个 Linphone 账户 | 建议 Linphone + MicroSIP 双客户端，或使用手机作为第二端 |
| Linphone 显示已注册但呼叫失败 | 检查 `sip.external_ip` 是否为 `127.0.0.1`（`setup-cli-demo.ps1` 会设置） |

开启 SIP 调试：

```powershell
$env:SIP_DEBUG = "1"
$env:LOG_LEVEL = "debug"
.\bin\openswitch.exe run -config configs\config.yaml
```

---

## 相关文档

- [docs/SIP_TESTING.md](docs/SIP_TESTING.md) — SIP 桥接原理、TLS/SRTP、gophone
- [docs/WEBRTC_TESTING.md](docs/WEBRTC_TESTING.md) — WebRTC HTTP API、媒体说明
- [cli.md](cli.md) — 分机、Dialplan 管理命令
