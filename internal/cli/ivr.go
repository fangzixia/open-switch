// ivr.go CLI：IVR 流程与节点子命令树。
package cli

import (
	"context"
	"fmt"

	"github.com/open-switch/open-switch/internal/store"
	"github.com/spf13/cobra"
)

// newIVRCmd IVR 流程与节点管理。
func newIVRCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ivr",
		Short: "IVR flows and nodes",
	}
	cmd.AddCommand(newIVRFlowCmd())
	cmd.AddCommand(newIVRNodeCmd())
	return cmd
}

// newIVRFlowCmd 流程级 CRUD 与入口节点设置。
func newIVRFlowCmd() *cobra.Command {
	flow := &cobra.Command{Use: "flow", Short: "IVR flows"}

	flow.AddCommand(&cobra.Command{
		Use:   "create [name]",
		Short: "Create IVR flow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			id, err := st.CreateIVRFlow(context.Background(), args[0])
			if err != nil {
				return err
			}
			fmt.Printf("flow id=%d\n", id)
			return nil
		},
	})
	flow.AddCommand(&cobra.Command{
		Use:   "delete [name]",
		Short: "Delete IVR flow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.DeleteIVRFlow(context.Background(), args[0])
		},
	})
	flow.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List IVR flows",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			list, err := st.ListIVRFlows(context.Background())
			if err != nil {
				return err
			}
			for _, f := range list {
				fmt.Printf("%s entry_node=%d enabled=%v\n", f.Name, f.EntryNodeID, f.Enabled)
			}
			return nil
		},
	})
	flow.AddCommand(&cobra.Command{
		Use:   "enable [name]",
		Short: "Enable IVR flow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetIVRFlowEnabled(context.Background(), args[0], true)
		},
	})
	flow.AddCommand(&cobra.Command{
		Use:   "disable [name]",
		Short: "Disable IVR flow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetIVRFlowEnabled(context.Background(), args[0], false)
		},
	})

	var flowName string
	setEntry := &cobra.Command{
		Use:   "set-entry [node-id]",
		Short: "Set entry node for flow",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if flowName == "" {
				return fmt.Errorf("--flow required")
			}
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			var nodeID int64
			if _, err := fmt.Sscan(args[0], &nodeID); err != nil {
				return err
			}
			return st.SetIVREntry(context.Background(), flowName, nodeID)
		},
	}
	setEntry.Flags().StringVar(&flowName, "flow", "", "flow name")
	flow.AddCommand(setEntry)

	flow.AddCommand(&cobra.Command{
		Use:   "show [name]",
		Short: "Show IVR flow detail",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			f, err := st.ShowIVRFlow(context.Background(), args[0])
			if err != nil {
				return err
			}
			fmt.Printf("flow %s entry=%d enabled=%v nodes=%d\n", f.Name, f.EntryNodeID, f.Enabled, len(f.Nodes))
			for id, n := range f.Nodes {
				fmt.Printf("  node %d type=%s prompt=%s opts=%d\n", id, n.Type, n.PromptPath, len(n.Options))
			}
			return nil
		},
	})
	return flow
}

// newIVRNodeCmd 节点创建与菜单按键连线。
func newIVRNodeCmd() *cobra.Command {
	node := &cobra.Command{Use: "node", Short: "IVR nodes"}

	var (
		flowName                                    string
		nodeType, prompt, bridgeTarget, hangupCause string
		timeout, maxDigits                          int
		gotoID                                      int64
	)
	nodeAdd := &cobra.Command{
		Use:   "add",
		Short: "Add IVR node",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if flowName == "" || nodeType == "" {
				return fmt.Errorf("--flow and --type required")
			}
			id, err := st.AddIVRNode(context.Background(), flowName, store.IVRNode{
				Type:         nodeType,
				PromptPath:   prompt,
				TimeoutSec:   timeout,
				MaxDigits:    maxDigits,
				BridgeTarget: bridgeTarget,
				GotoNodeID:   gotoID,
				HangupCause:  hangupCause,
			})
			if err != nil {
				return err
			}
			fmt.Printf("node id=%d\n", id)
			return nil
		},
	}
	nodeAdd.Flags().StringVar(&flowName, "flow", "", "flow name")
	nodeAdd.Flags().StringVar(&nodeType, "type", "menu", "menu|play|bridge|hangup|goto")
	nodeAdd.Flags().StringVar(&prompt, "prompt", "", "wav file relative to ivr.prompt_dir")
	nodeAdd.Flags().IntVar(&timeout, "timeout", 10, "dtmf timeout seconds")
	nodeAdd.Flags().IntVar(&maxDigits, "max-digits", 1, "max dtmf digits")
	nodeAdd.Flags().StringVar(&bridgeTarget, "bridge-to", "", "bridge target extension")
	nodeAdd.Flags().Int64Var(&gotoID, "goto", 0, "goto node id")
	nodeAdd.Flags().StringVar(&hangupCause, "cause", "NORMAL_CLEARING", "hangup cause")
	node.AddCommand(nodeAdd)

	var nodeID, nextID int64
	var digit string
	link := &cobra.Command{
		Use:   "link",
		Short: "Link menu digit to next node",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.LinkIVROption(context.Background(), nodeID, digit, nextID)
		},
	}
	link.Flags().Int64Var(&nodeID, "node", 0, "menu node id")
	link.Flags().StringVar(&digit, "digit", "", "dtmf digit")
	link.Flags().Int64Var(&nextID, "next", 0, "next node id")
	node.AddCommand(link)

	return node
}
