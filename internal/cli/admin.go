// admin.go CLI：热重载、排空与就绪探针。
package cli

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"

	"github.com/spf13/cobra"
)

// newAdminCmd 运行时管理：重载、排空、就绪检查。
func newAdminCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "admin",
		Short: "Runtime administration",
	}
	var baseURL, token string
	cmd.PersistentFlags().StringVar(&baseURL, "url", "", "server base URL")
	cmd.PersistentFlags().StringVar(&token, "token", "", "admin token")

	cmd.AddCommand(&cobra.Command{
		Use:   "reload",
		Short: "Reload DB config on running server",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			tok, err := adminToken(token)
			if err != nil {
				return err
			}
			resp, data, err := httpDo(context.Background(), http.MethodPost, base+"/api/v1/admin/reload", nil, tok)
			// 服务未启动时不视为 CLI 失败（配置将在下次 run 生效）。
			if err != nil {
				fmt.Println("server not reachable; config will apply on next run")
				return nil
			}
			if err := httpExpectOK(resp, data); err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		},
	})

	var drainEnable bool
	drain := &cobra.Command{
		Use:   "drain",
		Short: "Enable or disable call draining (requires cluster.enabled)",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			tok, err := adminToken(token)
			if err != nil {
				return err
			}
			resp, data, err := httpDo(context.Background(), http.MethodPost, base+"/api/v1/drain",
				map[string]bool{"enable": drainEnable}, tok)
			if err != nil {
				return err
			}
			if err := httpExpectOK(resp, data); err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		},
	}
	drain.Flags().BoolVar(&drainEnable, "enable", true, "true to stop accepting new calls")
	cmd.AddCommand(drain)

	cmd.AddCommand(&cobra.Command{
		Use:   "ready",
		Short: "Check readyz (exit 1 if not ready)",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			client := &http.Client{Timeout: httpDoTimeout()}
			req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, base+"/readyz", nil)
			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				fmt.Fprintf(os.Stderr, "not ready: HTTP %d\n", resp.StatusCode)
				os.Exit(1)
			}
			fmt.Println("ready")
			return nil
		},
	})
	return cmd
}

// httpDoTimeout admin/ready 等探针的 HTTP 超时。
func httpDoTimeout() time.Duration {
	return 10 * time.Second
}
