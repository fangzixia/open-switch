package sip

import (
	"testing"

	"github.com/emiago/sipgo/sip"
)

// 验证 REGISTER Contact 端口为 0 时，从 UDP 源地址补全绑定端口。
func TestContactBindingFillsPortFromSource(t *testing.T) {
	req := sip.NewRequest(sip.REGISTER, sip.Uri{User: "bob", Host: "127.0.0.1", Port: 5060})
	req.AppendHeader(&sip.ContactHeader{
		Address: sip.Uri{User: "sipcall", Host: "127.0.0.1", Port: 0},
	})
	req.SetSource("127.0.0.1:60767")

	addr, ok := contactBinding(req, "bob")
	if !ok {
		t.Fatal("expected binding")
	}
	if addr.Port != 60767 {
		t.Fatalf("port=%d want 60767", addr.Port)
	}
	if addr.Host != "127.0.0.1" {
		t.Fatalf("host=%q", addr.Host)
	}
}
