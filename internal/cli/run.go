// run.go CLI：启动主服务进程。
package cli

import (
	"context"
	"log/slog"
	"os"

	"github.com/open-switch/open-switch/internal/app"
	"github.com/open-switch/open-switch/internal/config"
	"github.com/spf13/cobra"
)

// newRunCmd 启动软交换主进程。
func newRunCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "run",
		Short: "Start the softswitch server",
		RunE: func(cmd *cobra.Command, args []string) error {
			logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
			cfg, err := config.Load(cfgPath)
			if err != nil {
				return err
			}
			if dsnFlag != "" {
				cfg.DB.DSN = dsnFlag
			}
			if len(cfg.SIP.Users) > 0 {
				logger.Warn("sip.users in YAML is deprecated; use openswitch extension add")
			}
			logger = logger.With("node_id", cfg.NodeID)
			application, err := app.New(cfg, logger)
			if err != nil {
				return err
			}
			return application.Run(context.Background())
		},
	}
	return cmd
}
