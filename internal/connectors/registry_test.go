package connectors

import "testing"

func TestAlertRelayExplicitOptIn(t *testing.T) {
	t.Setenv("HART_ALERTS_ENABLED", "false")
	if g, e := OperatorAlerts("a"); e != nil || g != nil {
		t.Fatal("active without opt-in")
	}
	t.Setenv("HART_ALERTS_ENABLED", "true")
	t.Setenv("HART_ALERTS_TENANT_ID", "a")
	t.Setenv("HART_ALERTS_APPROVED", "false")
	if _, e := OperatorAlerts("a"); e != ErrGatewayDisabled {
		t.Fatal("active without approval")
	}
	t.Setenv("HART_ALERTS_APPROVED", "true")
	if _, e := OperatorAlerts("b"); e != ErrGatewayDisabled {
		t.Fatal("wrong tenant")
	}
	if _, e := OperatorAlerts("a"); e == nil {
		t.Fatal("missing credentials")
	}
}
func TestRegistryDoesNotImplyApproval(t *testing.T) {
	t.Setenv("CONNECTOR_NSZU_CLIENT_ID", "test")
	t.Setenv("CONNECTOR_NSZU_CLIENT_SECRET", "test")
	t.Setenv("CONNECTOR_NSZU_TOKEN_URL", "https://example.invalid/token")
	for _, base := range []string{"https://example.invalid", "http://example.invalid", "https://user@example.invalid", "https:///broken", "https://example.invalid?redirect=1"} {
		t.Setenv("CONNECTOR_NSZU_BASE_URL", base)
		found := false
		for _, s := range FromEnv().Status() {
			if s.Name == "nszu" {
				found = true
				if s.Ready || s.Configured != (base == "https://example.invalid") {
					t.Fatal("incorrect status", base)
				}
			}
		}
		if !found {
			t.Fatal("missing nszu")
		}
	}
}
