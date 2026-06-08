// ctx.go CLI：共享的配置加载、Store 打开与日志辅助。
package cli

import (
	"context"
	"fmt"
	"log/slog"
	"os"

	"github.com/open-switch/open-switch/internal/config"
	"github.com/open-switch/open-switch/internal/store"
)

var (
	cfgPath string // 全局 --config 路径
	dsnFlag string // 全局 --dsn，覆盖配置文件中的 database.dsn
)

// loadConfig 加载 YAML 并校验 DSN 已配置。
func loadConfig() (*config.Config, error) {
	cfg, err := config.Load(cfgPath)
	if err != nil {
		return nil, err
	}
	if dsnFlag != "" {
		cfg.DB.DSN = dsnFlag
	}
	if cfg.DB.DSN == "" {
		return nil, fmt.Errorf("database.dsn is required (set in config or --dsn)")
	}
	return cfg, nil
}

// openStore 打开 PostgreSQL 配置库（含迁移）。
func openStore(ctx context.Context) (*config.Config, *store.Store, error) {
	cfg, err := loadConfig()
	if err != nil {
		return nil, nil, err
	}
	st, err := store.Open(ctx, cfg.DB.DSN)
	if err != nil {
		return nil, nil, err
	}
	return cfg, st, nil
}

// stderrLogger 供需要结构化日志的子命令使用。
func stderrLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: slog.LevelInfo}))
}
