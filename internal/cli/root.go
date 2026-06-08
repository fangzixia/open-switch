// Package cli 提供 openswitch 命令行：服务启动、配置管理与 HTTP API 运维。
package cli

import (
	"os"

	"github.com/spf13/cobra"
)

// Execute 运行根命令，失败时以退出码 1 结束进程。
func Execute() {
	if err := NewRoot().Execute(); err != nil {
		os.Exit(1)
	}
}

// NewRoot 构建 Cobra 命令树并注册全局 --config / --dsn 标志。
func NewRoot() *cobra.Command {
	root := &cobra.Command{
		Use:   "openswitch",
		Short: "open-switch softswitch",
	}
	root.PersistentFlags().StringVar(&cfgPath, "config", "configs/config.yaml", "bootstrap config file")
	root.PersistentFlags().StringVar(&dsnFlag, "dsn", "", "PostgreSQL DSN (overrides config)")

	root.AddCommand(newRunCmd())
	root.AddCommand(newVersionCmd())
	root.AddCommand(newConfigCmd())
	root.AddCommand(newExtensionCmd())
	root.AddCommand(newAgentCmd())
	root.AddCommand(newDialplanCmd())
	root.AddCommand(newIVRCmd())
	root.AddCommand(newAdminCmd())
	root.AddCommand(newCheckCmd())
	root.AddCommand(newStatusCmd())
	root.AddCommand(newCallCmd())
	root.AddCommand(newCDRCmd())
	root.AddCommand(newTestCmd())

	return root
}
