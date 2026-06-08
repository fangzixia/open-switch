# 命令行配置（PostgreSQL）

业务配置（分机、坐席、Dialplan、IVR）保存在 **PostgreSQL**，通过 `openswitch` 子命令管理，无需 Web 页面。

完整命令说明见项目根目录 **[cli.md](../cli.md)**。

基础设施（HTTP/SIP 监听、DSN）仍在 `configs/config.yaml`。

## 准备

```powershell
docker compose -f deploy/docker-compose.yml up postgres -d

copy configs\config.example.yaml configs\config.yaml
# 编辑 database.dsn

openswitch check config
```

服务启动时会**自动执行** SQL 迁移（无需单独命令）。

## 常用命令

```powershell
openswitch run --config configs\config.yaml

openswitch config set sip.external_ip 192.168.1.100
openswitch config set ivr.prompt_dir data/prompts
openswitch config keys

openswitch agent create sales --name 销售组
openswitch extension add 1001 --password pass1001 --agent sales
openswitch extension disable 1001

openswitch dialplan rule add --priority 5 --to-prefix ivr: --action ivr --target main
openswitch dialplan rule disable --id 1

openswitch ivr flow create main
openswitch ivr node add --flow main --type menu --prompt welcome.wav
openswitch ivr flow set-entry 1 --flow main
openswitch ivr node link --node 1 --digit 1 --next 2

openswitch admin reload
openswitch status sessions
openswitch cdr list --limit 10
openswitch test smoke
```

## 子命令一览

| 命令 | 说明 |
|------|------|
| `run` | 启动软交换 |
| `version` | 版本信息 |
| `check config` / `check runtime` | 配置与探针检查 |
| `config set/get/list/unset/keys` | 系统 KV |
| `extension add/rm/list/set-password/enable/disable/set-display` | SIP 分机 |
| `agent create/delete/list/bind/unbind/enable/disable/update` | 坐席组 |
| `dialplan rule add/list/rm/enable/disable/update` | 路由规则 |
| `ivr flow ...` / `ivr node add/link` | IVR 建模 |
| `admin reload/drain/ready` | 运行时管理 |
| `status sessions/session/cluster` | 会话与集群 |
| `call originate/hangup` | 外呼与挂断 |
| `cdr list/show` | 话单 |
| `test sip/webrtc/smoke` | 真实呼叫联调 |

全局参数：`--config`、`--dsn`。

## 与 YAML 的关系

| 项 | 存储 |
|----|------|
| `http.listen`, `sip.listen`, `database.dsn` | YAML |
| 分机密码、Dialplan、IVR | PostgreSQL |
| `sip.users`（YAML） | 已弃用 |

修改监听端口需 **重启** `run`；分机/Dialplan/IVR 可 `admin reload`。

## Admin API

```http
POST /api/v1/admin/reload
POST /api/v1/drain          # body: {"enable":true}
GET  /api/v1/sessions
POST /api/v1/calls/originate
X-Admin-Token: <admin.token>
```

未配置 token 时，reload 仅允许本机访问。
