package dialplan

import "testing"

func TestRouteWebRTC(t *testing.T) {
	e := NewEngine(nil)
	r := e.Route(Context{From: "bob", To: "webrtc:alice"})
	if r.Action != ActionWebRTC || r.Target != "alice" {
		t.Fatalf("got %+v", r)
	}
}

func TestRouteBridge(t *testing.T) {
	e := NewEngine(nil)
	r := e.Route(Context{From: "alice", To: "bob"})
	if r.Action != ActionBridge || r.Target != "bob" {
		t.Fatalf("got %+v", r)
	}
}
