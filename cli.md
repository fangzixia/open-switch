# open-switch CLI 命令手册

`openswitch` 为单一可执行文件：业务配置写入 **PostgreSQL**，基础设施（监听地址、数据库 DSN）写在 **YAML** 配置文件。

```powershell
# 查看总帮助
openswitch --help

# 查看某子命令帮助
openswitch extension --help
openswitch dialplan rule add --help
```

---

## 全局参数

所有子命令均支持（写在子命令**后面**也可）：

| 参数 | 默认值 | 说明 |
|------|--------|------|
| `--config` | `configs/config.yaml` | Bootstrap 配置文件路径 |
| `--dsn` | （空，用 YAML） | PostgreSQL 连接串，覆盖 `database.dsn` |

**PowerShell 注意**：请使用 `--config`，不要用 `-config`（会被解析成 `-c`）。

**数据库密码含 `@`**：DSN 中必须 URL 编码，例如 `postgres@123` → `postgres%40123`。

```yaml
database:
  dsn: "postgres://postgres:postgres%40123@127.0.0.1:30088/openswitch?sslmode=disable"
```

**SQL 迁移**：无需单独命令；`openswitch run` 或任意连库的 CLI 子命令在连接数据库时会**自动执行** schema 迁移。

---

## 配置分层

| 存储位置 | 内容 | 修改方式 |
|----------|------|----------|
| `configs/config.yaml` | `http.listen`、`sip.listen`、`database.dsn`、`admin.token` 等 | 编辑 YAML，**需重启** `run` |
| PostgreSQL | 分机、坐席、Dialplan、IVR、系统 KV | 本手册 CLI 命令；多数可 `admin reload` 热加载 |

---

## run — 启动软交换

```text
openswitch run [--config <path>]
```

| 说明 | |
|------|--|
| 作用 | 启动 SIP / WebRTC / HTTP API 服务进程 |
| 依赖 | `database.dsn` 必填且 PostgreSQL 可连 |
| 端口 | 默认 HTTP `:8080`，SIP `0.0.0.0:5060`（见 YAML） |

**示例**

```powershell
openswitch run --config configs\config.yaml
```

**兼容写法**（自动等价于 `run`）：

```powershell
openswitch --config configs\config.yaml
```

**常用 HTTP 端点**（服务运行中）

| 方法 | 路径 | 说明 |
|------|------|------|
| GET | `/healthz` | 存活探针 |
| GET | `/readyz` | 就绪探针（drain 时为 503） |
| GET | `/metrics` | Prometheus 指标 |
| GET | `/demo/` | WebRTC 演示页 |
| POST | `/api/v1/admin/reload` | 热加载 DB 配置（见 admin） |

---

## config — 系统参数（KV）

数据表：`settings`。

### config set

```text
openswitch config set <key> <value>
```

设置或更新一条系统参数。

**常用 key**

| key | 说明 | 示例 |
|-----|------|------|
| `sip.external_ip` | SIP/RTP 对外 IP | `192.168.1.100` |
| `ivr.prompt_dir` | IVR 语音文件目录 | `data/prompts` |

**示例**

```powershell
openswitch config set sip.external_ip 127.0.0.1
openswitch config set ivr.prompt_dir data\prompts
```

### config get

```text
openswitch config get <key>
```

输出该 key 的 value。

### config list

```text
openswitch config list
```

列出全部 `key=value`。

### config unset

```text
openswitch config unset <key>
```

删除一条系统参数。

### config keys

```text
openswitch config keys
```

列出推荐 KV 键及说明（`openswitch config keys` 输出第三列为 `reload` 或 `restart`）。

---

## extension — SIP 分机

数据表：`extensions`（Digest 注册密码、可选归属坐席）。

### extension add

```text
openswitch extension add <username> --password <pass> [--agent <code>] [--display <name>]
```

| 参数 | 必填 | 说明 |
|------|------|------|
| `username` | 是 | 分机号 / SIP 用户名 |
| `--password` | 是 | 注册与鉴权密码 |
| `--agent` | 否 | 所属坐席组 code |
| `--display` | 否 | 显示名 |

**示例**

```powershell
openswitch extension add 1001 --password pass1001 --agent sales --display 前台
```

### extension rm

```text
openswitch extension rm <username>
```

删除分机。

### extension set-password

```text
openswitch extension set-password <username> --password <new-pass>
```

修改分机密码。

### extension list

```text
openswitch extension list
```

列出全部分机（用户名、坐席、是否启用）。

### extension enable / disable

```text
openswitch extension enable <username>
openswitch extension disable <username>
```

停用后该分机无法通过 Digest 鉴权（`enabled=false`）。

### extension set-display

```text
openswitch extension set-display <username> --display <name>
```

---

## agent — 坐席 / 班组

数据表：`agents`；分机通过 `extensions.agent_id` 关联。

### agent create

```text
openswitch agent create <code> [--name <显示名>]
```

**示例**

```powershell
openswitch agent create sales --name 销售组
```

### agent delete

```text
openswitch agent delete <code>
```

删除坐席组（分机 `agent_id` 会置空）。

### agent list

```text
openswitch agent list
```

### agent bind

```text
openswitch agent bind <agent-code> <username>
```

将分机绑定到坐席组。

### agent unbind

```text
openswitch agent unbind <username>
```

解除分机与坐席组的绑定。

### agent enable / disable

```text
openswitch agent enable <code>
openswitch agent disable <code>
```

### agent update

```text
openswitch agent update <code> --name <显示名>
```

---

## dialplan — 路由规则

数据表：`dialplan_rules`；按 **priority 升序** 匹配，先命中先生效。

### dialplan rule add

```text
openswitch dialplan rule add [flags]
```

| 参数 | 默认 | 说明 |
|------|------|------|
| `--priority` | `50` | 数字越小越优先 |
| `--match-to` | | 被叫精确匹配 |
| `--to-prefix` | | 被叫前缀匹配 |
| `--match-from` | | 主叫精确匹配 |
| `--from-prefix` | | 主叫前缀匹配 |
| `--action` | **必填** | 见下表 |
| `--target` | | 目标分机号或 IVR 流程名 |
| `--cause` | | `hangup` 时的 SIP 原因文案 |

**action 取值**

| action | 含义 | target |
|--------|------|--------|
| `bridge` | SIP 两方桥接 | 目标分机（空则用被叫号码） |
| `webrtc` | 转 WebRTC 等待用户 | `webrtc:` 后的用户名 |
| `ivr` | 进入 IVR 流程 | IVR 流程名（如 `main`） |
| `hangup` | 拒绝呼叫 | 可选 `--cause` |

**示例**

```powershell
# WebRTC：被叫 webrtc:alice
openswitch dialplan rule add --priority 10 --to-prefix webrtc: --action webrtc

# IVR：被叫 ivr:main（或按你规则匹配 to_prefix）
openswitch dialplan rule add --priority 5 --to-prefix ivr: --action ivr --target main

# 默认：其余呼叫桥接到被叫分机
openswitch dialplan rule add --priority 100 --action bridge
```

### dialplan rule list

```text
openswitch dialplan rule list
```

### dialplan rule rm

```text
openswitch dialplan rule rm --id <rule-id>
```

按 `rule list` 输出的 id 删除规则。

### dialplan rule enable / disable

```text
openswitch dialplan rule enable --id <rule-id>
openswitch dialplan rule disable --id <rule-id>
```

### dialplan rule update

```text
openswitch dialplan rule update --id <rule-id> [flags]
```

未指定的 flag 保持原值（与 `add` 相同的 `--priority`、`--to-prefix`、`--action` 等）。

---

## ivr — IVR 流程

数据表：`ivr_flows`、`ivr_nodes`、`ivr_node_options`。  
语音文件为 **WAV**，路径相对 `ivr.prompt_dir`（可用 `config set ivr.prompt_dir` 配置）。

### 节点类型（`node add --type`）

| type | 说明 |
|------|------|
| `menu` | 播放提示音并收 DTMF，按 `node link` 跳转 |
| `play` | 仅播放，可选 `--goto` 指定下一节点 |
| `bridge` | 桥接到 SIP 分机，需 `--bridge-to` |
| `hangup` | 挂断，可选 `--cause` |
| `goto` | 跳到 `--goto` 指定节点 id |

---

### ivr flow create

```text
openswitch ivr flow create <name>
```

创建空流程，返回 `flow id`。

### ivr flow delete

```text
openswitch ivr flow delete <name>
```

### ivr flow list

```text
openswitch ivr flow list
```

### ivr flow set-entry

```text
openswitch ivr flow set-entry <node-id> --flow <name>
```

设置流程入口节点。

### ivr flow show

```text
openswitch ivr flow show <name>
```

查看流程内所有节点与选项。

### ivr flow enable / disable

```text
openswitch ivr flow enable <name>
openswitch ivr flow disable <name>
```

禁用后运行时不再加载该流程。

---

### ivr node add

```text
openswitch ivr node add [flags]
```

| 参数 | 默认 | 说明 |
|------|------|------|
| `--flow` | **必填** | 流程名 |
| `--type` | `menu` | 节点类型 |
| `--prompt` | | WAV 文件名或相对路径 |
| `--timeout` | `10` | DTMF 超时（秒） |
| `--max-digits` | `1` | 最大收号位数 |
| `--bridge-to` | | `bridge` 目标分机 |
| `--goto` | `0` | `goto` / `play` 的下一节点 id |
| `--cause` | `NORMAL_CLEARING` | `hangup` 原因 |

**示例**

```powershell
openswitch ivr node add --flow main --type menu --prompt welcome.wav --timeout 10
# 假设返回 node id=1
openswitch ivr node add --flow main --type bridge --bridge-to 1001
# 假设返回 node id=2
openswitch ivr flow set-entry 1 --flow main
openswitch ivr node link --node 1 --digit 1 --next 2
```

### ivr node link

```text
openswitch ivr node link --node <id> --digit <0-9|*|#> --next <node-id>
```

为 `menu` 节点配置按键分支。

---

## admin — 运行时管理

### admin reload

```text
openswitch admin reload [--url <base>] [--token <token>]
```

| 参数 | 说明 |
|------|------|
| `--url` | 默认 `http://127.0.0.1` + YAML 中 `http.listen` |
| `--token` | 默认 YAML 中 `admin.token`；非空时请求头 `X-Admin-Token` |

向运行中的服务发送 `POST /api/v1/admin/reload`，重新从数据库加载：

- 分机与密码  
- Dialplan 规则  
- IVR 流程  
- 系统 KV（如 `sip.external_ip`）

未配置 `admin.token` 时，仅允许本机访问。

**示例**

```powershell
openswitch admin reload
```

服务未启动时会提示下次 `run` 时生效，不报错退出。

### admin drain

```text
openswitch admin drain [--enable true|false] [--url] [--token]
```

`POST /api/v1/drain`（需 YAML 中 `cluster.enabled: true`）。

### admin ready

```text
openswitch admin ready [--url]
```

检查 `GET /readyz`；不就绪时进程退出码为 1（便于脚本）。

---

## check — 配置与运行时检查

```text
openswitch check config
openswitch check runtime [--url <base>]
```

| 子命令 | 说明 |
|--------|------|
| `config` | 校验 YAML、连接 PostgreSQL（含自动迁移） |
| `runtime` | 请求 `/healthz` 与 `/readyz` |

---

## status — 会话与集群状态

全局 flag：`--url`、`--token`（同 admin）。

```text
openswitch status sessions
openswitch status session <call-id>
openswitch status cluster
```

---

## call — 呼叫控制

```text
openswitch call originate --to <callee> [--from <caller>] [--url] [--token]
openswitch call hangup <call-id> [--url] [--token]
```

对应 `POST /api/v1/calls/originate` 与 `POST /api/v1/sessions/{id}/hangup`。

---

## cdr — 话单

```text
openswitch cdr list [--limit 20] [--since <RFC3339>]
openswitch cdr show <call-id>
```

优先查 PostgreSQL（`cdr.dsn` 或 `database.dsn`），否则读 `cdr.fallback_file`（默认 `data/cdr.jsonl`）。

---

## test — 真实呼叫联调

包装 `sipcall` / `webrtccall`（与 `openswitch` 同目录或 `bin/` 下）。

```text
openswitch test sip dial -from alice -pass alice -to bob -proxy 127.0.0.1:5060
openswitch test sip peer -user bob -pass bob -listen 127.0.0.1:5090 -proxy 127.0.0.1:5060
openswitch test webrtc -mode wait -user alice -video
openswitch test smoke [--url] [--skip-video]
```

`test smoke`：healthz → SIP alice→bob → WebRTC wait（需服务已启动且分机 alice/bob 已配置）。

---

## version

```text
openswitch version
```

---

## 典型上线流程

```powershell
# 1. 编辑 configs\config.yaml（database.dsn 等）
openswitch check config

# 2. 启动（自动建表/迁移）
openswitch run --config configs\config.yaml
openswitch check runtime

# 3. 另开终端：业务配置
openswitch agent create sales --name 销售组
openswitch extension add 1001 --password pass1001 --agent sales
openswitch config set sip.external_ip 你的公网或内网IP

openswitch ivr flow create main
openswitch ivr node add --flow main --type menu --prompt welcome.wav
openswitch ivr flow set-entry 1 --flow main
openswitch dialplan rule add --priority 5 --to-prefix ivr: --action ivr --target main

# 4. 热加载（无需重启）
openswitch admin reload
```

---

## 相关文档

- [docs/CLI_ADMIN.md](docs/CLI_ADMIN.md) — 运维说明  
- [docs/DEPLOYMENT_SME.md](docs/DEPLOYMENT_SME.md) — 单机部署  
- [docs/SIP_TESTING.md](docs/SIP_TESTING.md) — SIP 联调  
- [docs/WEBRTC_TESTING.md](docs/WEBRTC_TESTING.md) — WebRTC 联调  
