// test.go CLI：集成测试（sip / webrtc / smoke）。
package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
)

// newTestCmd 集成测试入口（sipcall / webrtccall / smoke）。
func newTestCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "test",
		Short: "Real call integration tests (sipcall / webrtccall)",
	}
	cmd.AddCommand(newTestSIPCmd())
	cmd.AddCommand(newTestWebRTCCmd())
	cmd.AddCommand(newTestSmokeCmd())
	return cmd
}

// newTestSIPCmd 透传参数调用 sipcall 二进制。
func newTestSIPCmd() *cobra.Command {
	sip := &cobra.Command{
		Use:   "sip [subcommand] [flags...]",
		Short: "Run sipcall helper (e.g. test sip dial -from alice -to bob -proxy 127.0.0.1:5060)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return fmt.Errorf("usage: openswitch test sip <register|peer|dial|answer> [flags...]")
			}
			return runTestBinary("sipcall", args)
		},
		Args: cobra.ArbitraryArgs,
	}
	return sip
}

// newTestWebRTCCmd 透传参数调用 webrtccall 二进制。
func newTestWebRTCCmd() *cobra.Command {
	webrtc := &cobra.Command{
		Use:   "webrtc",
		Short: "Run webrtccall helper (pass-through flags)",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runTestBinary("webrtccall", args)
		},
	}
	webrtc.Args = cobra.ArbitraryArgs
	return webrtc
}

// newTestSmokeCmd 端到端冒烟：healthz → SIP 桥接 → 可选 WebRTC。
func newTestSmokeCmd() *cobra.Command {
	var baseURL string
	var skipVideo bool
	smoke := &cobra.Command{
		Use:   "smoke",
		Short: "Quick health + optional SIP/WebRTC checks",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
			defer cancel()

			if err := waitHealth(ctx, base); err != nil {
				return fmt.Errorf("healthz: %w", err)
			}
			fmt.Println("PASS healthz")

			sipBin := findTestBinary("sipcall")
			if _, err := os.Stat(sipBin); err != nil {
				fmt.Fprintf(os.Stderr, "skip SIP tests: %v\n", err)
				return nil
			}

			peerCtx, peerCancel := context.WithCancel(ctx)
			defer peerCancel()
			peer := exec.CommandContext(peerCtx, sipBin,
				"peer", "-user", "bob", "-pass", "bob", "-listen", "127.0.0.1:5090", "-proxy", "127.0.0.1:5060", "-duration", "30s", "-expect-media")
			peer.Stderr = os.Stderr
			if err := peer.Start(); err != nil {
				return fmt.Errorf("sip peer: %w", err)
			}
			defer func() { _ = peer.Process.Kill() }()
			time.Sleep(2 * time.Second)

			dial := exec.CommandContext(ctx, sipBin,
				"dial", "-from", "alice", "-pass", "alice", "-to", "bob", "-proxy", "127.0.0.1:5060", "-duration", "5s", "-tone")
			dial.Stdout = os.Stdout
			dial.Stderr = os.Stderr
			if err := dial.Run(); err != nil {
				return fmt.Errorf("sip dial: %w", err)
			}
			fmt.Println("PASS sip bridge")

			if skipVideo {
				return nil
			}

			wrtcBin := findTestBinary("webrtccall")
			if _, err := os.Stat(wrtcBin); err != nil {
				fmt.Fprintf(os.Stderr, "skip WebRTC: %v\n", err)
				return nil
			}

			waitCtx, waitCancel := context.WithCancel(ctx)
			defer waitCancel()
			wait := exec.CommandContext(waitCtx, wrtcBin, "-mode", "wait", "-user", "alice", "-video", "-hold", "15s")
			wait.Stdout = os.Stdout
			wait.Stderr = os.Stderr
			if err := wait.Start(); err != nil {
				return fmt.Errorf("webrtc wait: %w", err)
			}
			time.Sleep(2 * time.Second)
			dial2 := exec.CommandContext(ctx, sipBin,
				"dial", "-from", "bob", "-pass", "bob", "-to", "webrtc:alice", "-proxy", "127.0.0.1:5060", "-duration", "6s", "-tone")
			dial2.Stdout = os.Stdout
			dial2.Stderr = os.Stderr
			if err := dial2.Run(); err != nil {
				_ = wait.Process.Kill()
				return fmt.Errorf("sip->webrtc dial: %w", err)
			}
			_ = wait.Wait()
			fmt.Println("PASS webrtc wait path")
			return nil
		},
	}
	smoke.Flags().StringVar(&baseURL, "url", "", "server base URL")
	smoke.Flags().BoolVar(&skipVideo, "skip-video", false, "skip WebRTC smoke step")
	return smoke
}

// waitHealth 轮询 /healthz 直至成功或上下文取消。
func waitHealth(ctx context.Context, base string) error {
	client := &http.Client{Timeout: 3 * time.Second}
	for {
		req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+"/healthz", nil)
		resp, err := client.Do(req)
		if err == nil && resp.StatusCode == http.StatusOK {
			resp.Body.Close()
			return nil
		}
		if resp != nil {
			resp.Body.Close()
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// findTestBinary 在可执行文件旁或 ../bin 查找测试辅助程序。
func findTestBinary(name string) string {
	exe, err := os.Executable()
	if err == nil {
		dir := filepath.Dir(exe)
		candidates := []string{
			filepath.Join(dir, name+".exe"),
			filepath.Join(dir, name),
			filepath.Join(dir, "..", "bin", name+".exe"),
			filepath.Join(dir, "..", "bin", name),
		}
		for _, p := range candidates {
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p
			}
		}
	}
	return name
}

// runTestBinary 执行测试二进制并将退出码传递给当前进程。
func runTestBinary(name string, args []string) error {
	bin := findTestBinary(name)
	cmd := exec.Command(bin, args...)
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	cmd.Stdin = os.Stdin
	if err := cmd.Run(); err != nil {
		if exit, ok := err.(*exec.ExitError); ok {
			os.Exit(exit.ExitCode())
		}
		return err
	}
	return nil
}
