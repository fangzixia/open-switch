// register.go 修正 REGISTER Contact，使动态 UDP 端口对 registrar 可见。
package main

import "github.com/emiago/diago"

// patchRegisterContact 在 UDP 绑定完成后修正 REGISTER 的 Contact 主机/端口。
// diago 默认用 ExternalPort，动态端口客户端在注册前常为 0。
func patchRegisterContact(tx *diago.RegisterTransaction, host string, port int) {
	if tx == nil || tx.Origin == nil || port <= 0 {
		return
	}
	c := tx.Origin.Contact()
	if c == nil {
		return
	}
	if host != "" {
		c.Address.Host = host
	}
	c.Address.Port = port
	if c.Address.User == "" {
		c.Address.User = "sipcall"
	}
	if c.Address.Scheme == "" {
		c.Address.Scheme = "sip"
	}
}
