// status.go CLI：会话与集群状态查询。
package cli

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

// newStatusCmd 通过 HTTP API 查询会话与集群状态。
func newStatusCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "status",
		Short: "Runtime status via HTTP API",
	}
	var baseURL, token string
	cmd.PersistentFlags().StringVar(&baseURL, "url", "", "server base URL")
	cmd.PersistentFlags().StringVar(&token, "token", "", "admin token")

	cmd.AddCommand(&cobra.Command{
		Use:   "sessions",
		Short: "List active sessions",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			tok, err := adminToken(token)
			if err != nil {
				return err
			}
			resp, data, err := httpDo(context.Background(), "GET", base+"/api/v1/sessions", nil, tok)
			if err != nil {
				return err
			}
			if err := httpExpectOK(resp, data); err != nil {
				return err
			}
			var out struct {
				Active   int `json:"active"`
				Sessions []struct {
					ID    string `json:"id"`
					State string `json:"state"`
				} `json:"sessions"`
			}
			if err := json.Unmarshal(data, &out); err != nil {
				return err
			}
			fmt.Printf("active=%d\n", out.Active)
			for _, s := range out.Sessions {
				fmt.Printf("  %s state=%s\n", s.ID, s.State)
			}
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "session [id]",
		Short: "Show one session",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			tok, err := adminToken(token)
			if err != nil {
				return err
			}
			resp, data, err := httpDo(context.Background(), "GET", base+"/api/v1/sessions/"+args[0], nil, tok)
			if err != nil {
				return err
			}
			if err := httpExpectOK(resp, data); err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "cluster",
		Short: "List cluster nodes",
		RunE: func(cmd *cobra.Command, args []string) error {
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			tok, err := adminToken(token)
			if err != nil {
				return err
			}
			resp, data, err := httpDo(context.Background(), "GET", base+"/api/v1/cluster/nodes", nil, tok)
			if err != nil {
				return err
			}
			if err := httpExpectOK(resp, data); err != nil {
				return err
			}
			fmt.Println(string(data))
			return nil
		},
	})
	return cmd
}
