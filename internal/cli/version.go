// version.go CLI：打印构建版本信息。
package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

// version、commit 由构建时 -ldflags 注入。
var (
	version = "dev"
	commit  = "none"
)

// newVersionCmd 打印版本与提交哈希。
func newVersionCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "version",
		Short: "Print version",
		Run: func(cmd *cobra.Command, args []string) {
			fmt.Printf("openswitch %s (%s)\n", version, commit)
		},
	}
}
