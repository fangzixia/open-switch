# 小型企业本地化部署（单机单进程）

## 结论

**满足「一个进程启动」**：生产只需运行 `openswitch` 一个二进制，SIP、WebRTC、HTTP API、CDR、指标、Dialplan 均在同一进程内以 goroutine 运行。

```text
openswitch 进程
├── HTTP  :8080   （API、/demo、/metrics、/healthz）
├── SIP   :5060   （UDP/TCP，diago）
└── WebRTC        （pion，经 HTTP 信令，RTP 在进程内桥接）
```

## 推荐配置（单进程 + PostgreSQL）

复制并按需修改配置：

```powershell
copy configs\config.example.yaml configs\config.yaml
docker compose -f deploy/docker-compose.yml up postgres -d
```

关键项：

| 配置 | 建议 | 说明 |
|------|------|------|
| `database.dsn` | **必填** | 业务配置库（分机/坐席/IVR）；**首次 `run` 自动建表** |
| `cluster.enabled` | `false` | 单机不必启 Redis |
| `cdr.dsn` | 留空 | CDR 可写 `data/cdr.jsonl` |
| `recording.enabled` | 按需 | 本地目录 `data/recordings` |

分机、Dialplan、IVR 用 CLI 写入数据库，见 [CLI_ADMIN.md](CLI_ADMIN.md)。

启动：

```powershell
openswitch run -config configs\config.yaml
```

仅此一个服务进程（或 Windows 服务 / systemd 包装同一可执行文件）。

## 可选能力（非必须）

| 能力 | 额外依赖 | 何时需要 |
|------|----------|----------|
| 多节点集群 | Redis | 多台 open-switch 水平扩展 |
| CDR 入库 | 同一 PG DSN | SQL 报表（可复用 database.dsn） |
| 监控大盘 | Prometheus + Grafana | 运维可视化（可后装） |
| WebRTC 复杂 NAT | coturn（独立进程） | 跨公网浏览器常需 TURN |

默认 `stun_urls` 使用 Google STUN，**不是本机进程**，仅辅助 WebRTC 打洞；内网纯 SIP 可忽略。

## Docker

**单机**（仅一个容器 = 一个进程）：

```powershell
docker compose -f deploy/docker-compose.yml up openswitch --build
```

监控与 Redis 在 compose 的 `observability`、`cluster` profile 中，**默认不启动**。

## 与测试工具区分

`sipcall`、`webrtccall` 为联调客户端，**不属于**生产部署组件。
