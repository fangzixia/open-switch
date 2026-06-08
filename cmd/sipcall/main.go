// sipcall 是用于 open-switch 真实通话联调的最小 SIP 软终端（非单元测试替身）。
package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/emiago/diago"
	"github.com/emiago/sipgo/sip"
)

func main() {
	if len(os.Args) < 2 {
		printUsage()
		os.Exit(2)
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	var err error
	switch os.Args[1] {
	case "register":
		err = runRegister(ctx, logger, os.Args[2:])
	case "answer":
		err = runAnswer(ctx, logger, os.Args[2:])
	case "dial":
		err = runDial(ctx, logger, os.Args[2:])
	case "peer":
		err = runPeer(ctx, logger, os.Args[2:])
	default:
		printUsage()
		os.Exit(2)
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "sipcall: %v\n", err)
		os.Exit(1)
	}
}

// printUsage 输出子命令帮助到 stderr。
func printUsage() {
	fmt.Fprintf(os.Stderr, `sipcall — real SIP client for open-switch manual/E2E tests

Usage:
  sipcall register -user <u> -pass <p> -proxy <host:5060> [-expires 3600s]
  sipcall answer   -listen <host:port> [-duration 8s]
  sipcall dial     -from <u> -to <user> -proxy <host:5060> [-duration 8s] [-tone] [-expect-media]
  sipcall peer     -user <u> -pass <p> -listen <host:port> -proxy <host:5060> [-duration 30s] [-expect-media]

Examples:
  sipcall register -user bob -pass bob -proxy 127.0.0.1:5060
  sipcall peer -user bob -pass bob -listen 127.0.0.1:5090 -proxy 127.0.0.1:5060
  sipcall dial -from alice -to bob -proxy 127.0.0.1:5060 -duration 8s
  sipcall dial -from alice -to webrtc:alice -proxy 127.0.0.1:5060
`)
}

// runRegister 向交换机发送 REGISTER 并保持注册直至收到信号。
func runRegister(ctx context.Context, logger *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("register", flag.ExitOnError)
	user := fs.String("user", "", "username")
	pass := fs.String("pass", "", "password")
	proxy := fs.String("proxy", "127.0.0.1:5060", "registrar host:port")
	expires := fs.Duration("expires", 3600*time.Second, "registration expiry")
	_ = fs.Parse(args)

	if *user == "" || *pass == "" {
		return fmt.Errorf("-user and -pass required")
	}
	host, port, err := splitHostPort(*proxy, 5060)
	if err != nil {
		return err
	}

	dc, err := newDiagoClient(logger, "127.0.0.1", 0)
	if err != nil {
		return err
	}
	defer dc.Close()
	dg := dc.dg

	recipient := sip.Uri{User: *user, Host: host, Port: port}
	logger.Info("registering", "uri", recipient.String())
	if err := dg.Register(ctx, recipient, diago.RegisterOptions{
		Username: *user,
		Password: *pass,
		Expiry:   *expires,
	}); err != nil {
		return err
	}
	logger.Info("registered OK", "user", *user)
	<-ctx.Done()
	return ctx.Err()
}

// runAnswer 监听入局 INVITE，应答后可选发送/检测测试音。
func runAnswer(ctx context.Context, logger *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("answer", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:5090", "bind host:port")
	duration := fs.Duration("duration", 0, "auto hangup after (0 = until signal)")
	expectMedia := fs.Bool("expect-media", false, "fail if no inbound RTP tone detected")
	tone := fs.Bool("tone", false, "send test tone while answered")
	_ = fs.Parse(args)

	host, port, err := splitHostPort(*listen, 5090)
	if err != nil {
		return err
	}

	dc, err := newDiagoClient(logger, host, port)
	if err != nil {
		return err
	}
	defer dc.Close()
	dg := dc.dg

	logger.Info("waiting for INVITE", "listen", *listen)
	return dg.Serve(ctx, func(in *diago.DialogServerSession) {
		logger.Info("incoming", "from", in.FromUser(), "to", in.ToUser())
		_ = in.Trying()
		_ = in.Ringing()
		if err := in.Answer(); err != nil {
			logger.Error("answer failed", "error", err)
			return
		}
		logger.Info("call answered, media active")
		callCtx := in.Context()
		cancelTone := runMediaSender(callCtx, in, *tone, logger)
		defer cancelTone()
		win := mediaWindow(*duration)
		done := make(chan error, 1)
		go func() { done <- finishMediaCheck(in, *expectMedia, win, logger) }()
		if *duration > 0 {
			select {
			case <-callCtx.Done():
			case <-time.After(*duration):
				_ = in.Hangup(callCtx)
				logger.Info("hangup after duration")
			}
		} else {
			<-callCtx.Done()
		}
		cancelTone()
		if err := <-done; err != nil {
			logger.Error("media check", "error", err)
		}
		logger.Info("call ended")
	})
}

// runPeer 在同一 UDP 端口上注册并自动应答（Contact 与媒体端口一致，供桥接联调）。
func runPeer(ctx context.Context, logger *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("peer", flag.ExitOnError)
	user := fs.String("user", "", "username")
	pass := fs.String("pass", "", "password")
	listen := fs.String("listen", "127.0.0.1:5090", "bind host:port")
	proxy := fs.String("proxy", "127.0.0.1:5060", "registrar")
	duration := fs.Duration("duration", 30*time.Second, "run time (0 = until signal)")
	expectMedia := fs.Bool("expect-media", true, "fail if no inbound RTP tone detected")
	tone := fs.Bool("tone", false, "send test tone while answered")
	_ = fs.Parse(args)
	if *user == "" || *pass == "" {
		return fmt.Errorf("-user and -pass required")
	}
	var mediaErr error
	host, port, err := splitHostPort(*listen, 5090)
	if err != nil {
		return err
	}
	ph, pport, err := splitHostPort(*proxy, 5060)
	if err != nil {
		return err
	}

	dc, err := newDiagoClient(logger, host, port)
	if err != nil {
		return err
	}
	defer dc.Close()
	dg := dc.dg

	serveCtx, cancel := context.WithCancel(ctx)
	if *duration > 0 {
		go func() {
			<-time.After(*duration)
			cancel()
		}()
	}

	serveErr := make(chan error, 1)
	go func() {
		serveErr <- dg.Serve(serveCtx, func(in *diago.DialogServerSession) {
			logger.Info("incoming", "from", in.FromUser(), "to", in.ToUser())
			_ = in.Trying()
			_ = in.Ringing()
			if err := in.Answer(); err != nil {
				logger.Error("answer failed", "error", err)
				return
			}
			logger.Info("answered")
			callCtx := in.Context()
			cancelTone := runMediaSender(callCtx, in, *tone, logger)
			defer cancelTone()
			win := mediaWindow(*duration)
			done := make(chan error, 1)
			go func() { done <- finishMediaCheck(in, *expectMedia, win, logger) }()
			<-callCtx.Done()
			cancelTone()
			if err := <-done; err != nil {
				logger.Error("media check", "error", err)
				mediaErr = err
			}
		})
	}()

	bindHost, bindPort, err := dc.waitBind(5 * time.Second)
	if err != nil {
		return err
	}
	_ = writePeerPort(bindHost, bindPort)
	logger.Info("listening", "addr", fmt.Sprintf("%s:%d", bindHost, bindPort))

	regURI := sip.Uri{User: *user, Host: ph, Port: pport}
	tx, err := dg.RegisterTransaction(ctx, regURI, diago.RegisterOptions{
		Username: *user,
		Password: *pass,
		Expiry:   3600 * time.Second,
	})
	if err != nil {
		return err
	}
	patchRegisterContact(tx, bindHost, bindPort)
	regCtx, regCancel := context.WithTimeout(ctx, 10*time.Second)
	if err := tx.Register(regCtx); err != nil {
		regCancel()
		return fmt.Errorf("register: %w", err)
	}
	regCancel()
	logger.Info("registered", "user", *user, "contact", fmt.Sprintf("%s:%d", bindHost, bindPort))
	go func() { _ = tx.QualifyLoop(ctx) }()

	if err := <-serveErr; err != nil && serveCtx.Err() == nil {
		return err
	}
	if mediaErr != nil {
		return mediaErr
	}
	return nil
}

// runDial 主叫指定被叫；支持 webrtc:user 通过 X-Open-Switch-Dial 头路由。
func runDial(ctx context.Context, logger *slog.Logger, args []string) error {
	fs := flag.NewFlagSet("dial", flag.ExitOnError)
	from := fs.String("from", "alice", "caller username (From)")
	pass := fs.String("pass", "", "password if registering before dial")
	to := fs.String("to", "", "callee user or full URI user part")
	proxy := fs.String("proxy", "127.0.0.1:5060", "open-switch host:port")
	duration := fs.Duration("duration", 8*time.Second, "talk time before hangup")
	tone := fs.Bool("tone", true, "send 440Hz test tone during call")
	expectMedia := fs.Bool("expect-media", false, "fail if no inbound RTP tone detected")
	_ = fs.Parse(args)

	if *to == "" {
		return fmt.Errorf("-to required")
	}
	if *pass == "" {
		*pass = *from
	}

	host, port, err := splitHostPort(*proxy, 5060)
	if err != nil {
		return err
	}

	dc, err := newDiagoClient(logger, "127.0.0.1", 0)
	if err != nil {
		return err
	}
	defer dc.Close()
	dg := dc.dg

	// 主叫先 REGISTER，便于交换机识别 From（失败仅告警，不阻断拨号）。
	regURI := sip.Uri{User: *from, Host: host, Port: port}
	tx, err := dg.RegisterTransaction(ctx, regURI, diago.RegisterOptions{
		Username: *from,
		Password: *pass,
		Expiry:   3600 * time.Second,
	})
	if err == nil {
		regCtx, regCancel := context.WithTimeout(ctx, 8*time.Second)
		if err := tx.Register(regCtx); err != nil {
			logger.Warn("register failed", "error", err)
		}
		regCancel()
	}

	var recipient sip.Uri
	var inviteHdrs []sip.Header
	// webrtc:alice 无法原样放进 SIP URI，改为 INVITE alice@交换机并带扩展头。
	if strings.HasPrefix(*to, "webrtc:") {
		ext := strings.TrimPrefix(*to, "webrtc:")
		recipient = sip.Uri{User: ext, Host: host, Port: port}
		inviteHdrs = []sip.Header{sip.NewHeader("X-Open-Switch-Dial", "webrtc")}
	} else {
		callee := *to
		if !strings.Contains(callee, "@") {
			callee = fmt.Sprintf("%s@%s:%d", callee, host, port)
		}
		if err := sip.ParseUri("sip:"+callee, &recipient); err != nil {
			return err
		}
	}

	logger.Info("dialing", "to", recipient.String())
	inviteCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()

	dialog, err := dg.Invite(inviteCtx, recipient, diago.InviteOptions{
		Username: *from,
		Password: *pass,
		Headers:  inviteHdrs,
	})
	if err != nil {
		return err
	}
	defer func() { _ = dialog.Hangup(dialog.Context()) }()

	logger.Info("call established", "id", dialog.ID)
	callCtx := dialog.Context()
	cancelTone := runMediaSender(callCtx, dialog, *tone, logger)
	defer cancelTone()
	win := mediaWindow(*duration)
	done := make(chan error, 1)
	go func() { done <- finishMediaCheck(dialog, *expectMedia, win, logger) }()
	select {
	case <-callCtx.Done():
	case <-time.After(*duration):
		logger.Info("hanging up after duration")
	}
	cancelTone()
	if err := <-done; err != nil {
		return err
	}
	return nil
}

// splitHostPort 解析 host:port；无端口时使用 defaultPort。
func splitHostPort(addr string, defaultPort int) (string, int, error) {
	if !strings.Contains(addr, ":") {
		return addr, defaultPort, nil
	}
	host, portStr, err := net.SplitHostPort(addr)
	if err != nil {
		return "", 0, err
	}
	var port int
	if _, err := fmt.Sscanf(portStr, "%d", &port); err != nil {
		return "", 0, fmt.Errorf("invalid port %q", portStr)
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return host, port, nil
}
