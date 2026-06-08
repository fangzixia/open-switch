// agent.go CLI：坐席与分机绑定管理。
package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

// newAgentCmd 坐席/班组及分机绑定管理。
func newAgentCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "agent",
		Short: "Agent groups (坐席/班组)",
	}
	var name string
	create := &cobra.Command{
		Use:   "create [code]",
		Short: "Create agent group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			id, err := st.CreateAgent(context.Background(), args[0], name)
			if err != nil {
				return err
			}
			fmt.Printf("created id=%d\n", id)
			return nil
		},
	}
	create.Flags().StringVar(&name, "name", "", "display name")
	cmd.AddCommand(create)

	cmd.AddCommand(&cobra.Command{
		Use:   "delete [code]",
		Short: "Delete agent group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.DeleteAgent(context.Background(), args[0])
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List agents",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			list, err := st.ListAgents(context.Background())
			if err != nil {
				return err
			}
			for _, a := range list {
				fmt.Printf("%s %s enabled=%v\n", a.Code, a.Name, a.Enabled)
			}
			return nil
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "enable [code]",
		Short: "Enable agent group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetAgentEnabled(context.Background(), args[0], true)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "disable [code]",
		Short: "Disable agent group",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetAgentEnabled(context.Background(), args[0], false)
		},
	})

	var updateName string
	update := &cobra.Command{
		Use:   "update [code]",
		Short: "Update agent group name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if updateName == "" {
				return fmt.Errorf("--name required")
			}
			return st.UpdateAgent(context.Background(), args[0], updateName)
		},
	}
	update.Flags().StringVar(&updateName, "name", "", "display name")
	cmd.AddCommand(update)

	cmd.AddCommand(&cobra.Command{
		Use:   "bind [agent-code] [username]",
		Short: "Bind extension to agent",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.BindExtension(context.Background(), args[0], args[1])
		},
	})

	cmd.AddCommand(&cobra.Command{
		Use:   "unbind [username]",
		Short: "Unbind extension from agent",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.UnbindExtension(context.Background(), args[0])
		},
	})
	return cmd
}
