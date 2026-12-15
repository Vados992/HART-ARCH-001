package httpapi

import "testing"

func TestCaseStatusTransitions(t *testing.T) {
	valid := [][2]string{{"open", "in_progress"}, {"open", "closed"}, {"in_progress", "waiting"}, {"in_progress", "resolved"}, {"waiting", "in_progress"}, {"waiting", "resolved"}, {"resolved", "in_progress"}, {"resolved", "closed"}}
	for _, p := range valid {
		if !validCaseStatusTransition(p[0], p[1]) {
			t.Fatalf("expected transition %s -> %s", p[0], p[1])
		}
	}
	invalid := [][2]string{{"closed", "open"}, {"open", "resolved"}, {"in_progress", "closed"}, {"waiting", "closed"}, {"resolved", "waiting"}}
	for _, p := range invalid {
		if validCaseStatusTransition(p[0], p[1]) {
			t.Fatalf("unexpected transition %s -> %s", p[0], p[1])
		}
	}
}
