// Package main 为 open-switch 命令行入口；兼容旧版 openswitch -config 参数。
package main

import (
	"os"

	"github.com/open-switch/open-switch/internal/cli"
)

func main() {
	// 兼容旧用法：openswitch -config path.yaml 等价于 openswitch run -config path.yaml
	if len(os.Args) >= 3 && (os.Args[1] == "-config" || os.Args[1] == "--config") {
		os.Args = append([]string{os.Args[0], "run"}, os.Args[1:]...)
	}
	cli.Execute()
}
