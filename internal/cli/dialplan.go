// dialplan.go CLI：拨号计划规则 CRUD。
package cli

import (
	"context"
	"fmt"

	"github.com/open-switch/open-switch/internal/store"
	"github.com/spf13/cobra"
)

// newDialplanCmd 拨号计划规则的增删改查。
func newDialplanCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "dialplan",
		Short: "Dialplan routing rules",
	}
	var (
		priority                   int
		matchTo, matchToPrefix     string
		matchFrom, matchFromPrefix string
		action, target, cause      string
	)
	rule := &cobra.Command{Use: "rule", Short: "Dialplan rules"}
	add := &cobra.Command{
		Use:   "add",
		Short: "Add dialplan rule",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if action == "" {
				return fmt.Errorf("--action required (bridge|webrtc|ivr|hangup)")
			}
			id, err := st.AddDialplanRule(context.Background(), store.DialplanRule{
				Priority:        priority,
				MatchTo:         matchTo,
				MatchToPrefix:   matchToPrefix,
				MatchFrom:       matchFrom,
				MatchFromPrefix: matchFromPrefix,
				Action:          action,
				Target:          target,
				Cause:           cause,
				Enabled:         true,
			})
			if err != nil {
				return err
			}
			fmt.Printf("rule id=%d\n", id)
			return nil
		},
	}
	add.Flags().IntVar(&priority, "priority", 50, "rule priority (lower first)")
	add.Flags().StringVar(&matchTo, "match-to", "", "exact to user")
	add.Flags().StringVar(&matchToPrefix, "to-prefix", "", "to prefix match")
	add.Flags().StringVar(&matchFrom, "match-from", "", "exact from user")
	add.Flags().StringVar(&matchFromPrefix, "from-prefix", "", "from prefix match")
	add.Flags().StringVar(&action, "action", "", "bridge|webrtc|ivr|hangup")
	add.Flags().StringVar(&target, "target", "", "target user or ivr flow name")
	add.Flags().StringVar(&cause, "cause", "", "hangup cause")
	rule.AddCommand(add)

	list := &cobra.Command{
		Use:   "list",
		Short: "List dialplan rules",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			list, err := st.ListDialplanRules(context.Background())
			if err != nil {
				return err
			}
			for _, r := range list {
				fmt.Printf("id=%d prio=%d action=%s to_prefix=%q target=%q enabled=%v\n", r.ID, r.Priority, r.Action, r.MatchToPrefix, r.Target, r.Enabled)
			}
			return nil
		},
	}
	rule.AddCommand(list)

	var ruleID int64
	rm := &cobra.Command{
		Use:   "rm",
		Short: "Remove rule by id",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.RemoveDialplanRule(context.Background(), ruleID)
		},
	}
	rm.Flags().Int64Var(&ruleID, "id", 0, "rule id")
	rule.AddCommand(rm)

	enableRule := &cobra.Command{
		Use:   "enable",
		Short: "Enable dialplan rule",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetDialplanRuleEnabled(context.Background(), ruleID, true)
		},
	}
	enableRule.Flags().Int64Var(&ruleID, "id", 0, "rule id")
	rule.AddCommand(enableRule)

	disableRule := &cobra.Command{
		Use:   "disable",
		Short: "Disable dialplan rule",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetDialplanRuleEnabled(context.Background(), ruleID, false)
		},
	}
	disableRule.Flags().Int64Var(&ruleID, "id", 0, "rule id")
	rule.AddCommand(disableRule)

	updateRule := &cobra.Command{
		Use:   "update",
		Short: "Update dialplan rule (unspecified flags keep current values)",
		RunE: func(cmd *cobra.Command, args []string) error {
			if ruleID == 0 {
				return fmt.Errorf("--id required")
			}
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			cur, err := st.GetDialplanRule(context.Background(), ruleID)
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("priority") {
				cur.Priority = priority
			}
			if cmd.Flags().Changed("match-to") {
				cur.MatchTo = matchTo
			}
			if cmd.Flags().Changed("to-prefix") {
				cur.MatchToPrefix = matchToPrefix
			}
			if cmd.Flags().Changed("match-from") {
				cur.MatchFrom = matchFrom
			}
			if cmd.Flags().Changed("from-prefix") {
				cur.MatchFromPrefix = matchFromPrefix
			}
			if cmd.Flags().Changed("action") {
				cur.Action = action
			}
			if cmd.Flags().Changed("target") {
				cur.Target = target
			}
			if cmd.Flags().Changed("cause") {
				cur.Cause = cause
			}
			if cur.Action == "" {
				return fmt.Errorf("action cannot be empty")
			}
			return st.UpdateDialplanRule(context.Background(), cur)
		},
	}
	updateRule.Flags().Int64Var(&ruleID, "id", 0, "rule id")
	updateRule.Flags().IntVar(&priority, "priority", 50, "rule priority")
	updateRule.Flags().StringVar(&matchTo, "match-to", "", "exact to user")
	updateRule.Flags().StringVar(&matchToPrefix, "to-prefix", "", "to prefix match")
	updateRule.Flags().StringVar(&matchFrom, "match-from", "", "exact from user")
	updateRule.Flags().StringVar(&matchFromPrefix, "from-prefix", "", "from prefix match")
	updateRule.Flags().StringVar(&action, "action", "", "bridge|webrtc|ivr|hangup")
	updateRule.Flags().StringVar(&target, "target", "", "target")
	updateRule.Flags().StringVar(&cause, "cause", "", "hangup cause")
	rule.AddCommand(updateRule)

	cmd.AddCommand(rule)
	return cmd
}
