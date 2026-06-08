// check.go CLI：配置与健康检查。
package cli

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/spf13/cobra"
)

// newCheckCmd 校验配置文件与运行中服务的健康端点。
func newCheckCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "check",
		Short: "Validate configuration and runtime",
	}
	var baseURL string
	cmd.AddCommand(&cobra.Command{
		Use:   "config",
		Short: "Validate YAML and database connectivity",
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := loadConfig(); err != nil {
				return err
			}
			fmt.Printf("config: ok (%s)\n", cfgPath)
			fmt.Printf("database.dsn: set\n")
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			_, st, err := openStore(ctx)
			if err != nil {
				return fmt.Errorf("database: %w", err)
			}
			st.Close()
			fmt.Println("database: connected (migrations applied)")
			return nil
		},
	})
	runtime := &cobra.Command{
		Use:   "runtime",
		Short: "Check healthz and readyz",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			client := &http.Client{Timeout: 5 * time.Second}
			for _, path := range []string{"/healthz", "/readyz"} {
				req, _ := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
				resp, err := client.Do(req)
				if err != nil {
					return fmt.Errorf("%s: %w", path, err)
				}
				resp.Body.Close()
				if resp.StatusCode != http.StatusOK {
					return fmt.Errorf("%s: HTTP %d", path, resp.StatusCode)
				}
				fmt.Printf("%s: ok\n", path)
			}
			return nil
		},
	}
	runtime.Flags().StringVar(&baseURL, "url", "", "server base URL")
	cmd.AddCommand(runtime)
	return cmd
}
