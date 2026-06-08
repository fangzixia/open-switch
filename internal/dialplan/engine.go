// Package dialplan 根据 YAML 或内存规则匹配主被叫并决定桥接、WebRTC 或挂断动作。
package dialplan

import (
	"fmt"
	"log/slog"
	"os"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// Action 拨号计划匹配后的执行动作。
type Action string

const (
	// ActionBridge 桥接到 SIP 目标。
	ActionBridge Action = "bridge"
	// ActionWebRTC 转 WebRTC 等待会话。
	ActionWebRTC Action = "webrtc"
	// ActionHangup 直接挂断。
	ActionHangup Action = "hangup"
	// ActionIVR 进入 IVR 流程。
	ActionIVR Action = "ivr"
)

// Match 规则的主被叫匹配条件（空字段表示不限制）。
type Match struct {
	To         string `yaml:"to"`
	ToPrefix   string `yaml:"to_prefix"`
	From       string `yaml:"from"`
	FromPrefix string `yaml:"from_prefix"`
}

// Rule 单条拨号计划：匹配条件 + 动作与目标。
type Rule struct {
	Match  Match  `yaml:"match"`
	Action Action `yaml:"action"`
	Target string `yaml:"target"`
	Cause  string `yaml:"cause"`
}

type fileConfig struct {
	Rules []Rule `yaml:"rules"`
}

// Context 一次路由查询的主被叫输入。
type Context struct {
	From string
	To   string
}

// Result 路由结果：动作、目标与可选挂断原因。
type Result struct {
	Action Action
	Target string
	Cause  string
}

// Engine 线程安全地持有规则列表并执行匹配。
type Engine struct {
	mu     sync.RWMutex
	rules  []Rule
	logger *slog.Logger
}

// Load 从文件加载拨号计划；无规则时使用 DefaultRules。
func Load(path string, logger *slog.Logger) (*Engine, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read dialplan: %w", err)
	}
	var fc fileConfig
	if err := yaml.Unmarshal(data, &fc); err != nil {
		return nil, fmt.Errorf("parse dialplan: %w", err)
	}
	if len(fc.Rules) == 0 {
		fc.Rules = DefaultRules()
	}
	return &Engine{rules: fc.Rules, logger: logger}, nil
}

// NewEngine 使用内置默认规则构造引擎。
func NewEngine(logger *slog.Logger) *Engine {
	return &Engine{rules: DefaultRules(), logger: logger}
}

// NewEngineFromRules 从内存规则切片构造；空切片时回退默认规则。
func NewEngineFromRules(rules []Rule, logger *slog.Logger) *Engine {
	if len(rules) == 0 {
		rules = DefaultRules()
	}
	return &Engine{rules: rules, logger: logger}
}

// Reload 热更新规则列表（管理 API 重载时调用）。
func (e *Engine) Reload(rules []Rule) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if len(rules) == 0 {
		rules = DefaultRules()
	}
	e.rules = rules
}

// DefaultRules 内置缺省：webrtc: 前缀走 WebRTC，其余桥接。
func DefaultRules() []Rule {
	return []Rule{
		{Match: Match{ToPrefix: "webrtc:"}, Action: ActionWebRTC},
		{Match: Match{}, Action: ActionBridge},
	}
}

// Route 按顺序匹配第一条规则并返回结果；无匹配时桥接到原始 To。
func (e *Engine) Route(ctx Context) Result {
	e.mu.RLock()
	rules := e.rules
	e.mu.RUnlock()
	for _, r := range rules {
		if !matchRule(r.Match, ctx) {
			continue
		}
		switch r.Action {
		case ActionWebRTC:
			user := ctx.To
			if strings.HasPrefix(user, "webrtc:") {
				user = strings.TrimPrefix(user, "webrtc:")
			}
			if r.Target != "" {
				user = r.Target
			}
			return Result{Action: ActionWebRTC, Target: user}
		case ActionHangup:
			return Result{Action: ActionHangup, Cause: r.Cause}
		case ActionIVR:
			target := r.Target
			if target == "" {
				target = ctx.To
			}
			return Result{Action: ActionIVR, Target: target}
		default:
			target := r.Target
			if target == "" {
				target = ctx.To
			}
			return Result{Action: ActionBridge, Target: target}
		}
	}
	return Result{Action: ActionBridge, Target: ctx.To}
}

// matchRule 判断主被叫是否满足 Match 中已填写的条件。
func matchRule(m Match, ctx Context) bool {
	if m.From != "" && m.From != ctx.From {
		return false
	}
	if m.FromPrefix != "" && !strings.HasPrefix(ctx.From, m.FromPrefix) {
		return false
	}
	if m.To != "" && m.To != ctx.To {
		return false
	}
	if m.ToPrefix != "" && !strings.HasPrefix(ctx.To, m.ToPrefix) {
		return false
	}
	return true
}
