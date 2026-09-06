package daemon

import "testing"

func TestWANHealthHysteresis(t *testing.T) {
	controller := &WANController{states: make(map[string]uplinkHealth)}
	for attempt := 1; attempt <= 2; attempt++ {
		changed, state := controller.updateState("wan", false, 0)
		if changed || !state.Healthy {
			t.Fatalf("failure %d changed=%v state=%#v", attempt, changed, state)
		}
	}
	changed, state := controller.updateState("wan", false, 0)
	if !changed || state.Healthy {
		t.Fatalf("third failure changed=%v state=%#v", changed, state)
	}
	changed, state = controller.updateState("wan", true, 12)
	if changed || state.Healthy {
		t.Fatalf("first recovery changed=%v state=%#v", changed, state)
	}
	changed, state = controller.updateState("wan", true, 10)
	if !changed || !state.Healthy || state.LatencyMillis != 10 {
		t.Fatalf("second recovery changed=%v state=%#v", changed, state)
	}
}
