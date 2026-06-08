// extension.go CLI：SIP 分机管理。
package cli

import (
	"context"
	"fmt"

	"github.com/spf13/cobra"
)

// newExtensionCmd SIP 分机管理。
func newExtensionCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "extension",
		Short: "SIP extensions",
	}
	var password, agent, display string
	add := &cobra.Command{
		Use:   "add [username]",
		Short: "Add extension",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if password == "" {
				return fmt.Errorf("--password required")
			}
			if err := st.AddExtension(context.Background(), args[0], password, display, agent); err != nil {
				return err
			}
			fmt.Println("ok")
			return nil
		},
	}
	add.Flags().StringVar(&password, "password", "", "SIP password")
	add.Flags().StringVar(&agent, "agent", "", "agent code")
	add.Flags().StringVar(&display, "display", "", "display name")
	cmd.AddCommand(add)

	cmd.AddCommand(&cobra.Command{
		Use:   "rm [username]",
		Short: "Remove extension",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.RemoveExtension(context.Background(), args[0])
		},
	})

	var newPass string
	setPass := &cobra.Command{
		Use:   "set-password [username]",
		Short: "Change password",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if newPass == "" {
				return fmt.Errorf("--password required")
			}
			return st.SetExtensionPassword(context.Background(), args[0], newPass)
		},
	}
	setPass.Flags().StringVar(&newPass, "password", "", "new password")
	cmd.AddCommand(setPass)

	cmd.AddCommand(&cobra.Command{
		Use:   "enable [username]",
		Short: "Enable extension",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetExtensionEnabled(context.Background(), args[0], true)
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "disable [username]",
		Short: "Disable extension",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetExtensionEnabled(context.Background(), args[0], false)
		},
	})

	var displayName string
	setDisplay := &cobra.Command{
		Use:   "set-display [username]",
		Short: "Set extension display name",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			return st.SetExtensionDisplay(context.Background(), args[0], displayName)
		},
	}
	setDisplay.Flags().StringVar(&displayName, "display", "", "display name")
	cmd.AddCommand(setDisplay)

	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List extensions",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			list, err := st.ListExtensions(context.Background())
			if err != nil {
				return err
			}
			for _, e := range list {
				fmt.Printf("%s agent=%s enabled=%v\n", e.Username, e.AgentCode, e.Enabled)
			}
			return nil
		},
	})
	return cmd
}
