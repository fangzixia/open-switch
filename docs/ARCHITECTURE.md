# 架构说明

详见项目根目录 [README.md](../README.md) 中的架构图与分阶段清单。

## 核心抽象

- **Session**：一次呼叫的控制边界，拥有唯一 `call_id`。
- **CallLeg**：单条媒体腿（`sip` 或 `webrtc`），挂载在 Session 上。
- **Bridge**：将两条 Leg 在 `Answered` 后关联，供 `internal/bridge` 做 RTP 转发。
- **CallController**：创建/销毁 Session，驱动状态机，向 **EventBus** 发布事件。

## 包依赖方向

```
cmd/openswitch → internal/app
internal/app → config, core, api, metrics, sip, webrtc
internal/sip → core, media
internal/webrtc → core, media, bridge
internal/bridge → core, media
internal/api → core
```

下层不得 import `internal/app`。
