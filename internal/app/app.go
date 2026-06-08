// Package app 组装并运行 open-switch：HTTP、SIP、WebRTC、集群、CDR 与优雅关停。
package app

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/prometheus/client_golang/prometheus/promhttp"

	"github.com/open-switch/open-switch/internal/api"
	"github.com/open-switch/open-switch/internal/cdr"
	"github.com/open-switch/open-switch/internal/cluster"
	"github.com/open-switch/open-switch/internal/config"
	"github.com/open-switch/open-switch/internal/core"
	"github.com/open-switch/open-switch/internal/dialplan"
	"github.com/open-switch/open-switch/internal/metrics"
	"github.com/open-switch/open-switch/internal/recording"
	"github.com/open-switch/open-switch/internal/sip"
	"github.com/open-switch/open-switch/internal/store"
	"github.com/open-switch/open-switch/internal/webrtc"
)

// App 持有进程内各子系统引用与 HTTP 服务器。
type App struct {
	cfg     *config.Config
	logger  *slog.Logger
	http    *http.Server
	ctrl    *core.CallController
	bus     *core.EventBus
	metrics *metrics.Registry
	cluster *cluster.Registry
	admin   *store.Store
	sipMod  *sip.Module
	rtcGw   *webrtc.Gateway
	cdrW    *cdr.Writer
}

// New 根据配置初始化数据库、呼叫控制、SIP/WebRTC、CDR 与 API 路由。
func New(cfg *config.Config, logger *slog.Logger) (*App, error) {
	if cfg.DB.DSN == "" {
		return nil, errors.New("database.dsn is required")
	}

	adminStore, err := store.Open(context.Background(), cfg.DB.DSN)
	if err != nil {
		return nil, err
	}
	logger.Info("database ready", "schema", "migrated on startup")

	bus := core.NewEventBus(128)
	mreg := metrics.NewRegistry()
	ctrl := core.NewCallController(bus, mreg)

	var dp *dialplan.Engine
	if adminStore != nil {
		dp = dialplan.NewEngineFromRules(adminStore.Snapshot().Dialplan, logger)
	} else {
		dp, err = dialplan.Load(cfg.Dialplan.File, logger)
		if err != nil {
			logger.Warn("dialplan load failed, using defaults", "error", err)
			dp = dialplan.NewEngine(logger)
		}
	}

	var rec *recording.Tap
	if cfg.Recording.Enabled {
		rec = recording.NewTap(cfg.Recording.Dir)
	}

	sipMod := sip.NewModule(cfg, ctrl, nil, dp, rec, adminStore, logger)
	rtcGw := webrtc.NewGateway(cfg, ctrl, sipMod, logger)
	sipMod.SetWebRTC(rtcGw)

	cdrW, err := cdr.New(cfg, logger)
	if err != nil {
		adminStore.Close()
		return nil, err
	}
	cdrW.Bind(ctrl)

	clusterReg, err := cluster.New(cfg, logger)
	if err != nil {
		adminStore.Close()
		return nil, err
	}
	bindCluster(ctrl, clusterReg)

	limiter := api.NewLimiter(cfg.RateLimit.MaxConcurrent, cfg.RateLimit.MaxCPS)
	apiSrv := api.NewServer(ctrl, sipMod, limiter, clusterReg, mreg, cfg.Admin.Token)
	apiSrv.SetReloadFunc(func() error {
		if err := adminStore.Reload(context.Background()); err != nil {
			return err
		}
		sipMod.ReloadAdmin()
		return nil
	})

	mux := http.NewServeMux()
	apiSrv.Register(mux)
	rtcGw.Register(mux)
	mux.Handle("GET /metrics", promhttp.Handler())

	handler := apiSrv.Handler(mux)

	return &App{
		cfg:     cfg,
		logger:  logger,
		ctrl:    ctrl,
		bus:     bus,
		metrics: mreg,
		cluster: clusterReg,
		admin:   adminStore,
		sipMod:  sipMod,
		rtcGw:   rtcGw,
		cdrW:    cdrW,
		http: &http.Server{
			Addr:    cfg.HTTP.Listen,
			Handler: handler,
		},
	}, nil
}

// Run 启动 SIP/WebRTC/HTTP，监听信号或错误后排空会话并关停。
func (a *App) Run(ctx context.Context) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	if err := a.sipMod.Setup(); err != nil {
		return err
	}

	if a.cluster != nil && a.cluster.Enabled() {
		go a.cluster.Start(ctx)
		go a.pollClusterMetrics(ctx)
	}

	errCh := make(chan error, 3)
	go func() { errCh <- a.sipMod.Start(ctx) }()
	go func() { errCh <- a.rtcGw.Start(ctx) }()
	go func() { errCh <- a.serveHTTP() }()
	go a.logEvents(ctx)

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case <-ctx.Done():
	case sig := <-sigCh:
		a.logger.Info("shutdown signal", "signal", sig.String())
	case err := <-errCh:
		// 子服务因 ctx 取消退出时不视为致命错误
		if err != nil && !errors.Is(err, context.Canceled) {
			return err
		}
	}

	cancel()
	if a.cluster != nil {
		a.cluster.SetDraining(true)
	}
	if a.metrics != nil {
		a.metrics.SetDraining(true)
	}

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), a.cfg.Shutdown.DrainTimeout)
	defer shutdownCancel()

	a.ctrl.Drain(a.cfg.Shutdown.DrainTimeout)
	a.bus.Close()
	_ = a.cdrW.Close()
	if a.cluster != nil {
		_ = a.cluster.Close()
	}
	if a.admin != nil {
		a.admin.Close()
	}
	return a.http.Shutdown(shutdownCtx)
}

// bindCluster 在会话创建/挂断时向 Redis 注册或注销呼叫亲和。
func bindCluster(ctrl *core.CallController, reg *cluster.Registry) {
	if reg == nil || !reg.Enabled() {
		return
	}
	ctrl.BeforeCreate(func(s *core.Session) error {
		return reg.RegisterCall(context.Background(), s.ID)
	})
	ctrl.OnHangup(func(s *core.Session) {
		reg.UnregisterCall(context.Background(), s.ID)
	})
}

// pollClusterMetrics 周期性刷新 Prometheus 中的集群节点数。
func (a *App) pollClusterMetrics(ctx context.Context) {
	ticker := time.NewTicker(15 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			nodes, err := a.cluster.ListNodes(ctx)
			if err != nil {
				continue
			}
			a.metrics.SetClusterNodes(len(nodes))
		}
	}
}

// serveHTTP 阻塞监听 HTTP；正常关停返回 nil。
func (a *App) serveHTTP() error {
	a.logger.Info("http listening", "addr", a.cfg.HTTP.Listen)
	if err := a.http.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// logEvents 将事件总线中的呼叫事件写入结构化日志。
func (a *App) logEvents(ctx context.Context) {
	ch := a.bus.Subscribe()
	for {
		select {
		case <-ctx.Done():
			return
		case e, ok := <-ch:
			if !ok {
				// 总线已 Close
				return
			}
			a.logger.Info("event", "name", e.Name, "call_id", e.CallID, "leg_id", e.LegID)
		}
	}
}
