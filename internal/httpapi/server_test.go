package httpapi

import "testing"

func TestValidCategory(t *testing.T) {
	for _, v := range []string{"social", "legal", "employment", "recovery", "navigation", "other"} {
		if !validCategory(v) {
			t.Fatalf("%q should be valid", v)
		}
	}
	for _, v := range []string{"clinical-note", "admin", "", "unknown"} {
		if validCategory(v) {
			t.Fatalf("%q should be invalid", v)
		}
	}
}
func TestHasRole(t *testing.T) {
	if !hasRole([]string{"veteran", "coordinator"}, "admin", "coordinator") {
		t.Fatal("expected role match")
	}
	if hasRole([]string{"veteran"}, "admin", "coordinator") {
		t.Fatal("unexpected role match")
	}
}
