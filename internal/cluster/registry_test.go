package cluster

import (
	"testing"
)

func TestLocalNodeWithoutRedis(t *testing.T) {
	r := &Registry{nodeID: "node-a", httpAd: ":8080", sipAd: ":5060"}
	n := r.LocalNode()
	if n.NodeID != "node-a" {
		t.Fatal(n)
	}
}

func TestDrainingFlag(t *testing.T) {
	r := &Registry{nodeID: "n1"}
	r.SetDraining(true)
	if !r.IsDraining() {
		t.Fatal("expected draining")
	}
}
