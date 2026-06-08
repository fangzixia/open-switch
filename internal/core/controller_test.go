package core

import "testing"

func TestLegStateTransitions(t *testing.T) {
	leg := NewCallLeg("call-1", LegTypeSIP, "sip:1001@local")
	steps := []State{StateRinging, StateAnswered, StateHeld, StateAnswered, StateEnded}
	for _, next := range steps {
		if err := leg.Transition(next); err != nil {
			t.Fatalf("transition to %s: %v", next, err)
		}
	}
	if leg.State != StateEnded {
		t.Fatalf("expected ended, got %s", leg.State)
	}
}

func TestCallFlowMockLegs(t *testing.T) {
	bus := NewEventBus(8)
	ctrl := NewCallController(bus, nil)
	s, err := ctrl.CreateSession()
	if err != nil {
		t.Fatal(err)
	}

	a, err := ctrl.AddLeg(s.ID, LegTypeSIP, "1001")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ctrl.AddLeg(s.ID, LegTypeWebRTC, "browser-1")
	if err != nil {
		t.Fatal(err)
	}
	if err := ctrl.AnswerLeg(s.ID, a.ID); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.AnswerLeg(s.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.Bridge(s.ID, a.ID, b.ID); err != nil {
		t.Fatal(err)
	}
	if err := ctrl.Hangup(s.ID, "NORMAL_CLEARING"); err != nil {
		t.Fatal(err)
	}
	if ctrl.ActiveSessions() != 0 {
		t.Fatalf("expected 0 sessions, got %d", ctrl.ActiveSessions())
	}
}
