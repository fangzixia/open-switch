// call.go CLI：外呼与挂断。
package cli

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
)

// newCallCmd 外呼与挂断等呼叫控制。
func newCallCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "call",
		Short: "Call control via HTTP API",
	}
	var baseURL, token, from, to string
	cmd.PersistentFlags().StringVar(&baseURL, "url", "", "server base URL")
	cmd.PersistentFlags().StringVar(&token, "token", "", "admin token")

	originate := &cobra.Command{
		Use:   "originate",
		Short: "Originate outbound SIP call",
		RunE: func(cmd *cobra.Command, args []string) error {
			if to == "" {
				return fmt.Errorf("--to required")
			}
			base, err := resolveBaseURL(baseURL)
			if err != nil {
				return err
			}
			tok, err := adminToken(token)
			if err != nil {
				return err
			}
			body := map[string]string{"from": from, "to": to}
			resp, data, err := httpDo(context.Background(), "POST", base+"/api/v1/calls/originate", body, tok)
			if err != nil {
				return err
			}
			if err := httpExpectOK(resp, data); err != nil {
				return err
			}
			var out map[string]any
			_ = json.Unmarshal(data, &out)
			fmt.Println(string(data))
			return nil
		},
	}
	originate.Flags().StringVar(&from, "from", "", "caller extension")
	originate.Flags().StringVar(&to, "to", "", "callee")
	cmd.AddCommand(originate)

	cmd.AddCommand(&cobra.Command{
		Use:   "hangup [call-id]",
		Short: "Hang up session",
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
			resp, data, err := httpDo(context.Background(), "POST", base+"/api/v1/sessions/"+args[0]+"/hangup", nil, tok)
			if err != nil {
				return err
			}
			if resp.StatusCode == 204 {
				fmt.Println("ok")
				return nil
			}
			return httpExpectOK(resp, data)
		},
	})
	return cmd
}
