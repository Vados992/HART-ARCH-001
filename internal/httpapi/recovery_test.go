package httpapi

import "testing"

func TestValidateRecoveryGoals(t *testing.T) {
	if err := validateRecoveryGoals([]string{"mobility", "employment"}); err != nil {
		t.Fatal(err)
	}
	for _, goals := range [][]string{nil, {}, {"mobility", "mobility"}, {"unknown"}, {" mobility "}, make([]string, 10)} {
		if err := validateRecoveryGoals(goals); err == nil {
			t.Fatalf("expected invalid goals to be rejected: %#v", goals)
		}
	}
}
func TestRecoveryStatusTransitions(t *testing.T) {
	valid := [][2]string{{"draft", "active"}, {"draft", "cancelled"}, {"active", "paused"}, {"active", "completed"}, {"paused", "active"}, {"paused", "cancelled"}}
	for _, pair := range valid {
		if !validRecoveryTransition(pair[0], pair[1]) {
			t.Fatalf("expected transition %s -> %s", pair[0], pair[1])
		}
	}
	invalid := [][2]string{{"draft", "completed"}, {"active", "draft"}, {"completed", "active"}, {"cancelled", "active"}, {"paused", "completed"}}
	for _, pair := range invalid {
		if validRecoveryTransition(pair[0], pair[1]) {
			t.Fatalf("unexpected transition %s -> %s", pair[0], pair[1])
		}
	}
}

func TestCoordinatorRecoveryTransitions(t *testing.T) {
	for _, p := range [][2]string{{"draft", "active"}, {"active", "paused"}, {"active", "completed"}, {"paused", "active"}, {"paused", "completed"}} {
		if !validCoordinatorRecoveryTransition(p[0], p[1]) {
			t.Fatalf("expected coordinator transition %s -> %s", p[0], p[1])
		}
	}
	for _, p := range [][2]string{{"draft", "cancelled"}, {"draft", "completed"}, {"active", "draft"}, {"completed", "active"}, {"cancelled", "active"}} {
		if validCoordinatorRecoveryTransition(p[0], p[1]) {
			t.Fatalf("unexpected coordinator transition %s -> %s", p[0], p[1])
		}
	}
}
