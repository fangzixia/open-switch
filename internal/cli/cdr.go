// cdr.go CLI：通话详单查询。
package cli

import (
	"fmt"
	"time"

	cdrpkg "github.com/open-switch/open-switch/internal/cdr"
	"github.com/spf13/cobra"
)

// newCDRCmd 查询通话详单（Postgres 或 JSONL）。
func newCDRCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "cdr",
		Short: "Call detail records",
	}
	var limit int
	var sinceStr string

	list := &cobra.Command{
		Use:   "list",
		Short: "List recent CDR records",
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			var since time.Time
			if sinceStr != "" {
				since, err = time.Parse(time.RFC3339, sinceStr)
				if err != nil {
					return fmt.Errorf("invalid --since: %w", err)
				}
			}
			recs, err := cdrpkg.ListRecords(cfg, limit, since)
			if err != nil {
				return err
			}
			for _, r := range recs {
				fmt.Printf("%s %s->%s cause=%s video=%v end=%s\n",
					r.CallID, r.Caller, r.Callee, r.HangupCause, r.HasVideo, r.EndAt.Format(time.RFC3339))
			}
			return nil
		},
	}
	list.Flags().IntVar(&limit, "limit", 20, "max records")
	list.Flags().StringVar(&sinceStr, "since", "", "RFC3339 lower bound on end_at")
	cmd.AddCommand(list)

	cmd.AddCommand(&cobra.Command{
		Use:   "show [call-id]",
		Short: "Show one CDR record",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			cfg, err := loadConfig()
			if err != nil {
				return err
			}
			r, err := cdrpkg.GetRecord(cfg, args[0])
			if err != nil {
				return err
			}
			fmt.Printf("call_id=%s node=%s\n", r.CallID, r.NodeID)
			fmt.Printf("caller=%s callee=%s\n", r.Caller, r.Callee)
			fmt.Printf("start=%s answer=%s end=%s\n", r.StartAt, r.AnswerAt, r.EndAt)
			fmt.Printf("cause=%s video=%v\n", r.HangupCause, r.HasVideo)
			return nil
		},
	})
	return cmd
}
