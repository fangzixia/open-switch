// config.go CLI：系统 KV 设置读写。
package cli

import (
	"context"
	"fmt"

	"github.com/open-switch/open-switch/internal/store"
	"github.com/spf13/cobra"
)

// newConfigCmd 管理系统 KV 设置（读写数据库）。
func newConfigCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "config",
		Short: "System settings (key/value in database)",
	}
	cmd.AddCommand(&cobra.Command{
		Use:   "set [key] [value]",
		Short: "Set a setting",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if err := st.SetSetting(context.Background(), args[0], args[1]); err != nil {
				return err
			}
			fmt.Println("ok")
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "get [key]",
		Short: "Get a setting",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			v, err := st.GetSetting(context.Background(), args[0])
			if err != nil {
				return err
			}
			fmt.Println(v)
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "unset [key]",
		Short: "Delete a setting",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			if err := st.DeleteSetting(context.Background(), args[0]); err != nil {
				return err
			}
			fmt.Println("ok")
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "keys",
		Short: "List recommended setting keys",
		RunE: func(cmd *cobra.Command, args []string) error {
			for _, k := range store.RecommendedSettings {
				reload := "reload"
				if !k.Reload {
					reload = "restart"
				}
				fmt.Printf("%s\t%s\t(%s)\n", k.Key, k.Desc, reload)
			}
			return nil
		},
	})
	cmd.AddCommand(&cobra.Command{
		Use:   "list",
		Short: "List all settings",
		RunE: func(cmd *cobra.Command, args []string) error {
			_, st, err := openStore(context.Background())
			if err != nil {
				return err
			}
			defer st.Close()
			m, err := st.ListSettings(context.Background())
			if err != nil {
				return err
			}
			for k, v := range m {
				fmt.Printf("%s=%s\n", k, v)
			}
			return nil
		},
	})
	return cmd
}
