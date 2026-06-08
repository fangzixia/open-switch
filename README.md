# open-switch

Go 实现的简化版软交换（类 FreeSWITCH），支持 **SIP + WebRTC** 音视频互通。面向**小型企业本地化**：默认**单进程**部署（`openswitch` 一个二进制）；多节点、Redis、PG 为可选扩展。

## 当前进度

| 阶段 | 状态 | 说明 |
|------|------|------|
| **0 工程基座** | **已完成** | 配置、JSON 日志、/healthz、/metrics、优雅关机 |
| **1 核心呼叫模型** | **已完成** | Session / CallLeg / Bridge / 事件总线 + 单元测试 |
| Spike 媒体 | 待开始 | diago SRTP/视频、pion 桥接、转码延迟 |
| **2 SIP 音频** | **已完成** | diago 入局、REGISTER Digest、InviteBridge 两方桥接、TLS/SRTP 配置 |
| **3 WebRTC 桥接** | **已完成** | pion 信令 API、/demo 页面、SIP↔WebRTC RTP 桥（PCMU） |
| **4 视频 H.264** | **已完成** | WebRTC 音视频；SIP 腿仍音频（见 PHASE4_5） |
| **5 运营** | **已完成** | Dialplan、CDR、录音占位、限流、外呼 API |
| **6 生产扩展** | **已完成** | Redis 节点心跳、呼叫亲和、drain、Grafana、压测说明 |

架构细节见 [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)。SIP 联调见 [docs/SIP_TESTING.md](docs/SIP_TESTING.md)。WebRTC 见 [docs/WEBRTC_TESTING.md](docs/WEBRTC_TESTING.md)。**真实通话 E2E** 见 [docs/REAL_CALL_TESTING.md](docs/REAL_CALL_TESTING.md)。阶段 4/5 见 [docs/PHASE4_5.md](docs/PHASE4_5.md)。阶段 6 见 [docs/PHASE6.md](docs/PHASE6.md)。

---

## 快速开始

```powershell
# 依赖
go mod tidy

# 构建与测试
make test
make build

# 运行（需 PostgreSQL；启动时自动 SQL 迁移，见 config.example.yaml）
openswitch run -config configs/config.yaml
```

单机部署见 [docs/DEPLOYMENT_SME.md](docs/DEPLOYMENT_SME.md)。**命令行配置**（分机/坐席/IVR/Dialplan → PostgreSQL）见 [cli.md](cli.md)（完整命令手册）与 [docs/CLI_ADMIN.md](docs/CLI_ADMIN.md)。

```powershell
# 健康检查
curl http://127.0.0.1:8080/healthz

# Prometheus 指标
curl http://127.0.0.1:8080/metrics

# WebRTC 演示页
start http://127.0.0.1:8080/demo/

# 挂断
curl -X POST http://127.0.0.1:8080/api/v1/sessions/{call_id}/hangup
```

Docker（默认仅 open-switch 单容器单进程）：

```powershell
docker compose -f deploy/docker-compose.yml up openswitch --build
```

可选监控/集群：`docker compose --profile observability up`、`--profile cluster up`。

---

## 目标与边界

| 纳入路线图 | 明确不做（或极晚） |
|------------|-------------------|
| SIP UAS/UAC、REGISTER、INVITE/REINVITE/BYE | TDM/E1、T.38 传真 |
| 音频 G.711/Opus；视频 H.264（1:1 桥接） | 大型会议 MCU |
| SIP 与 WebRTC 双向桥接 | 全量 FS 模块生态 |
| 两方桥接、Dialplan、CDR、HTTP/事件 API | 复杂 ACD/排队 |
| TLS 信令、SRTP、限流与指标 | 自研完整 SIP/RTP 栈 |

---

## 技术选型

| 层次 | 库 |
|------|-----|
| SIP 信令 | [sipgo](https://github.com/emiago/sipgo) |
| SIP 媒体对话 | [diago](https://github.com/emiago/diago) |
| WebRTC | [pion/webrtc](https://github.com/pion/webrtc)、[pion/rtp](https://github.com/pion/rtp) |
| SIP↔WebRTC 参考 | [pion/sip-to-webrtc](https://github.com/pion/example-webrtc-applications/tree/master/sip-to-webrtc) |
| 可观测 | prometheus/client_golang、slog |
| 集群状态 | Redis（go-redis，阶段 6） |

---

## 架构

```mermaid
flowchart TB
  subgraph clients [Clients]
    SIPPhone[SIP_Phone]
    Browser[WebRTC_Browser]
  end

  subgraph openswitch [open_switch]
    API[HTTP_API]
    EVT[Event_Bus]
    CC[Call_Controller]
    DP[Dialplan]
    SIPMod[SIP_diago]
    RTCMod[WebRTC_pion]
    Bridge[Media_Bridge]
  end

  subgraph infra [Infra]
    Redis[(Redis)]
    PG[(PostgreSQL)]
    Prom[Prometheus]
  end

  SIPPhone --> SIPMod
  Browser --> RTCMod
  SIPMod --> CC
  RTCMod --> CC
  CC --> DP
  CC --> Bridge
  CC --> EVT
  API --> CC
  CC --> Redis
  CC --> PG
  openswitch --> Prom
```

---

## 仓库结构

```
open-switch/
├── cmd/openswitch/          # 主进程
├── internal/
│   ├── app/                 # 生命周期、HTTP、优雅关机
│   ├── config/              # YAML 配置
│   ├── core/                # Session、CallLeg、Bridge、状态机、事件
│   ├── metrics/             # Prometheus
│   ├── api/                 # REST
│   ├── sip/                 # 阶段 2（占位）
│   ├── webrtc/              # 阶段 3（占位）
│   ├── bridge/              # 媒体桥（占位）
│   ├── media/               # 编解码（占位）
│   ├── dialplan/            # 阶段 5（占位）
│   ├── cdr/                 # 阶段 5（占位）
│   └── cluster/             # Redis 注册、呼叫亲和、drain
├── pkg/events/              # 通道事件类型
├── configs/                 # config.example.yaml
├── deploy/                  # docker-compose、prometheus.yml
└── docs/ARCHITECTURE.md
```

---

## 分阶段实施清单（跟踪用）

### 阶段 0：工程与可观测基座 — 已完成

- [x] Go module、Makefile
- [x] `configs/config.example.yaml`
- [x] 优雅关机 + `CallController.Drain`
- [x] slog JSON 日志 + 事件订阅日志
- [x] `GET /healthz`、`GET /metrics`
- [x] 指标 `openswitch_active_calls`、`openswitch_calls_total`、`openswitch_rtp_packets_total`

### 阶段 1：核心呼叫模型 — 已完成

- [x] `Session`、`CallLeg`（sip | webrtc）、`Bridge`
- [x] 状态机：`Idle → Ringing → Answered → Held → Ended`
- [x] 事件：`CHANNEL_CREATE`、`CHANNEL_ANSWER`、`CHANNEL_BRIDGE`、`CHANNEL_HANGUP`
- [x] `internal/core/controller_test.go` mock 全流程

### 阶段 2：SIP 音频 — 已完成

- [x] diago：REGISTER（Digest）、UAS 入局 INVITE
- [x] SDP：PCMU/PCMA（配置可扩展 Opus）
- [x] TLS（`tls_enabled` + 证书）、SRTP（`srtp_mode`: none/sdes/dtls）
- [x] 两方 SIP 桥接（`diago.Bridge` + `InviteBridge`，RTP 代理）

**验收**：Linphone / gophone ↔ open-switch ↔ Linphone（见 [docs/SIP_TESTING.md](docs/SIP_TESTING.md)）

### 阶段 3：WebRTC 音频 + SIP 互通 — 已完成

- [x] HTTP JSON SDP 信令（`/api/v1/webrtc/wait`、`/call`）
- [x] 浏览器 Demo（`/demo/`）
- [x] SIP→WebRTC（`webrtc:用户`）与 WebRTC→SIP
- [x] RTP 桥接（PCMU）；浏览器 DTLS-SRTP（pion）

**验收**：见 [docs/WEBRTC_TESTING.md](docs/WEBRTC_TESTING.md)

### 阶段 4：视频 — 已完成

- [x] WebRTC H.264（`video.enabled`）、Demo 音视频、PLI
- [ ] SIP↔SIP 视频（待 diago 多媒体）

### 阶段 5：运营 — 已完成

- [x] Dialplan、CDR、限流、外呼 API、录音占位

**验收**：见 [docs/PHASE4_5.md](docs/PHASE4_5.md)

### 阶段 6：生产化与扩展 — 已完成

- [x] Redis 节点注册与心跳、Call-ID 亲和（`SETNX`）
- [x] drain / `readyz` / `GET /api/v1/cluster/nodes`
- [x] Prometheus 指标 `openswitch_draining`、`openswitch_cluster_nodes`
- [x] docker-compose：Redis + Grafana；`sipp` 压测示例
- [ ] 跨节点 RTP（建议 rtpengine 侧车，见 PHASE6）

**验收**：见 [docs/PHASE6.md](docs/PHASE6.md)

---

## 关键设计决策

1. **媒体模式**：RTP 在 open-switch 终止（代理/桥接），便于录音、转码、SRTP。
2. **并发**：每 Session 独立状态；RTP 阶段 2 起用 worker 池。
3. **会议**：一期不做 MCU；多方接 SFU。
4. **SIP**：不自研解析，diago/sipgo 适配 `CallLeg`。
5. **时钟**：音频 20ms 帧。

---

## Spike（阶段 2 前建议并行）

| 风险 | 任务 |
|------|------|
| diago 视频/SRTP | 小程序验证 |
| Go RTP CPU | 500 路环回 + pprof |
| TURN | coturn 方案 |
| 转码延迟 | G.711↔Opus 基准 |

---

## 首期 MVP（v0.1）

**阶段 0 + 1 + 2 + 3**，并含 **TLS/SRTP + Prometheus + 限流**。

视频、集群、完整 Dialplan → v0.2 / v0.3。

---

## 调试工具

Wireshark、sngrep、[gophone](https://github.com/emiago/gophone)、sipp

参考：FreeSWITCH `switch_core_session.c`、pion `sip-to-webrtc`

---

## 许可证

待定。
