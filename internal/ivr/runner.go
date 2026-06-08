// Package ivr 根据数据库中的流程图在入向 SIP 对话上执行 IVR（放音、收号、桥接等）。
package ivr

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/emiago/diago"
	"github.com/open-switch/open-switch/internal/store"
)

// errDTMFDone 用于在 goroutine 内提前结束 DTMF 监听。
var errDTMFDone = errors.New("ivr-dtmf-done")

// BridgeFunc 将入向对话桥接到目标分机/号码。
type BridgeFunc func(ctx context.Context, in *diago.DialogServerSession, from, to string) error

// Runner 从 Store 快照读取 IVR 图并驱动 diago 对话。
type Runner struct {
	store  *store.Store
	logger *slog.Logger
	bridge BridgeFunc
}

// NewRunner 构造 IVR 执行器。
func NewRunner(st *store.Store, logger *slog.Logger, bridge BridgeFunc) *Runner {
	return &Runner{store: st, logger: logger, bridge: bridge}
}

// Run 应答入向呼叫并从流程入口节点开始执行。
func (r *Runner) Run(ctx context.Context, in *diago.DialogServerSession, flowName string) error {
	flow, ok := r.store.GetIVRFlow(flowName)
	if !ok || flow.EntryNodeID == 0 {
		return fmt.Errorf("ivr flow %q not found or no entry", flowName)
	}
	_ = in.Trying()
	_ = in.Ringing()
	if err := in.Answer(); err != nil {
		return err
	}
	return r.runNode(ctx, in, flow, flow.EntryNodeID)
}

// runNode 按节点类型分发：menu/play、goto、bridge、hangup。
func (r *Runner) runNode(ctx context.Context, in *diago.DialogServerSession, flow *store.IVRFlow, nodeID int64) error {
	node, ok := flow.Nodes[nodeID]
	if !ok {
		return fmt.Errorf("ivr node %d missing", nodeID)
	}
	switch strings.ToLower(node.Type) {
	case "menu", "play":
		if err := r.playPrompt(in, node.PromptPath); err != nil {
			r.logger.Warn("ivr play failed", "error", err, "path", node.PromptPath)
		}
		if strings.ToLower(node.Type) == "play" {
			if node.GotoNodeID > 0 {
				return r.runNode(ctx, in, flow, node.GotoNodeID)
			}
			return nil
		}
		digit, err := r.collectDTMF(ctx, in, node.TimeoutSec, node.MaxDigits)
		if err != nil {
			_ = in.Hangup(ctx)
			return err
		}
		for _, opt := range node.Options {
			if opt.Digit == digit {
				return r.runNode(ctx, in, flow, opt.NextNodeID)
			}
		}
		// 无效按键：重新播放当前菜单。
		r.logger.Info("ivr invalid digit", "digit", digit)
		return r.runNode(ctx, in, flow, nodeID)
	case "goto":
		if node.GotoNodeID == 0 {
			return fmt.Errorf("goto node without target")
		}
		return r.runNode(ctx, in, flow, node.GotoNodeID)
	case "bridge":
		target := node.BridgeTarget
		if target == "" {
			return fmt.Errorf("bridge node without target")
		}
		if r.bridge == nil {
			return fmt.Errorf("bridge handler not configured")
		}
		return r.bridge(ctx, in, in.FromUser(), target)
	case "hangup":
		cause := node.HangupCause
		if cause == "" {
			cause = "NORMAL_CLEARING"
		}
		_ = in.Hangup(ctx)
		return nil
	default:
		return fmt.Errorf("unknown ivr node type %q", node.Type)
	}
}

func (r *Runner) promptDir() string {
	return r.store.Snapshot().Setting(store.SettingIVRPromptDir, "data/prompts")
}

func (r *Runner) resolvePath(p string) string {
	if p == "" {
		return ""
	}
	if filepath.IsAbs(p) {
		return p
	}
	return filepath.Join(r.promptDir(), p)
}

func (r *Runner) playPrompt(in *diago.DialogServerSession, rel string) error {
	path := r.resolvePath(rel)
	if path == "" {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	pb, err := in.PlaybackCreate()
	if err != nil {
		return err
	}
	_, err = pb.Play(f, "audio/wav")
	return err
}

// collectDTMF 在超时内收集最多 maxDigits 位按键。
func (r *Runner) collectDTMF(ctx context.Context, in *diago.DialogServerSession, timeoutSec, maxDigits int) (string, error) {
	if timeoutSec <= 0 {
		timeoutSec = 10
	}
	if maxDigits <= 0 {
		maxDigits = 1
	}
	dtmf := in.AudioReaderDTMF()
	if dtmf == nil {
		return "", fmt.Errorf("dtmf reader unavailable")
	}
	type res struct {
		digits string
		err    error
	}
	ch := make(chan res, 1)
	var digits strings.Builder
	go func() {
		err := dtmf.Listen(func(d rune) error {
			digits.WriteRune(d)
			if digits.Len() >= maxDigits {
				return errDTMFDone
			}
			return nil
		}, time.Duration(timeoutSec)*time.Second)
		if errors.Is(err, errDTMFDone) {
			err = nil
		}
		ch <- res{digits: digits.String(), err: err}
	}()
	select {
	case <-ctx.Done():
		return "", ctx.Err()
	case out := <-ch:
		if out.err != nil {
			return "", out.err
		}
		if out.digits == "" {
			return "", fmt.Errorf("dtmf timeout")
		}
		return out.digits, nil
	}
}
