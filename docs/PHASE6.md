# 阶段 6：集群、容灾与压测

## 功能概览

| 能力 | 说明 |
|------|------|
| Redis 节点注册 | 心跳写入 `openswitch:node:{id}`，集合 `openswitch:nodes` |
| 呼叫亲和 | `openswitch:call:{session_id}` → 节点 ID，新呼叫 `SETNX` |
| Drain | `POST /api/v1/drain` 停止接新呼叫，已有会话正常结束 |
| 就绪探针 | `GET /readyz`：draining 时返回 503 |
| 集群 API | `GET /api/v1/cluster/nodes` |
| 指标 | `openswitch_draining`、`openswitch_cluster_nodes` |

跨节点 **RTP** 不在本阶段实现，生产建议侧车 [rtpengine](https://github.com/sipwise/rtpengine) 或 Kamailio + RTPEngine。

## 启用集群

`configs/config.yaml`：

```yaml
cluster:
  enabled: true
  heartbeat_interval: 10s
  node_ttl: 30s
  max_calls_per_node: 500
  advertise_http: "192.168.1.10:8080"
  advertise_sip: "192.168.1.10:5060"

redis:
  addr: "127.0.0.1:6379"
```

多实例：每进程不同 `node_id`，共享同一 Redis。

## API

```powershell
# 就绪（K8s readiness）
curl http://127.0.0.1:8080/readyz

# 进入 drain（不接新呼叫）
curl -X POST http://127.0.0.1:8080/api/v1/drain -H "Content-Type: application/json" -d "{\"enable\":true}"

# 恢复接呼
curl -X POST http://127.0.0.1:8080/api/v1/drain -d "{\"enable\":false}"

# 集群节点
curl http://127.0.0.1:8080/api/v1/cluster/nodes
```

优雅关机时进程会自动 `draining` 并等待 `shutdown.drain_timeout` 内会话结束。

## Docker：Prometheus + Grafana

```powershell
docker compose -f deploy/docker-compose.yml up --build
```

- Prometheus: http://127.0.0.1:9090  
- Grafana: http://127.0.0.1:3000 （admin / admin）  
- 数据源已预置指向 `prometheus:9090`

在 Grafana 中导入面板或新建，关注：

- `openswitch_active_calls`
- `openswitch_draining`
- `openswitch_cluster_nodes`

## sipp 压测（示例）

安装 [sipp](https://github.com/SIPp/sipp) 后，对 REGISTER + INVITE 做并发（需根据你的 dialplan 调整号码）：

```xml
<!-- deploy/sipp/uac.xml 简化示意：请按环境改 From/To -->
```

```powershell
sipp -sf deploy/sipp/uac.xml 127.0.0.1:5060 -l 10 -m 100 -r 5
```

压测前确认：

1. `cluster.enabled` 与 Redis 可用（多节点时）
2. `rate_limit` 上限高于压测并发
3. 观察 `/metrics` 中 `openswitch_calls_total`、`openswitch_active_calls`

## 验收清单

- [ ] 单节点 `cluster.enabled=false` 行为与阶段 5 一致
- [ ] 双节点共享 Redis，`/api/v1/cluster/nodes` 可见两个节点
- [ ] drain 后新 SIP INVITE 收到 503/486，`/readyz` 为 503
- [ ] drain 中已有通话可挂断结束
- [ ] SIGTERM 后进程在 `drain_timeout` 内清空会话
