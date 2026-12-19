package httpapi

import "testing"

func TestCaseStatusTransitions(t *testing.T) {
	valid := [][2]string{{"open", "review"}, {"assigned", "in_progress"}, {"waiting", "in_progress"}, {"in_progress", "waiting"}, {"in_progress", "resolved"}, {"resolved", "closed"}, {"closed", "in_progress"}, {"resolved", "in_progress"}}
	for _, p := range valid {
		if !validCaseStatusTransition(p[0], p[1]) {
			t.Fatalf("expected transition %s -> %s", p[0], p[1])
		}
	}
	invalid := [][2]string{{"open", "closed"}, {"open", "in_progress"}, {"waiting", "resolved"}, {"in_progress", "closed"}, {"review", "assigned"}, {"closed", "open"}}
	for _, p := range invalid {
		if validCaseStatusTransition(p[0], p[1]) {
			t.Fatalf("unexpected transition %s -> %s", p[0], p[1])
		}
	}
}
