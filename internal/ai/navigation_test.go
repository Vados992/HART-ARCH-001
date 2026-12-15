package ai

import "testing"

func TestNormalizeServiceType(t *testing.T) {
	for _, v := range []string{"medical", "rehabilitation", "psychological", "social", "legal", "employment", "education", "housing", "benefits"} {
		if got, err := NormalizeServiceType(v); err != nil || got != v {
			t.Fatalf("%q: got %q err=%v", v, got, err)
		}
	}
	if _, err := NormalizeServiceType("unknown"); err != ErrUnsupportedServiceType {
		t.Fatalf("expected unsupported type error, got %v", err)
	}
	if got, err := NormalizeServiceType("  "); err != nil || got != "" {
		t.Fatalf("empty filter should list all, got %q err=%v", got, err)
	}
}
