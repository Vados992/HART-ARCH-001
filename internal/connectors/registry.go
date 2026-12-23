package connectors

import (
	"net/url"
	"os"
	"strings"
)

type Status struct {
	Name       string `json:"name"`
	Configured bool   `json:"configured"`
	Ready      bool   `json:"ready"`
	Reason     string `json:"reason"`
}
type Registry struct{ items []Status }

// FromEnv checks configuration only. Provider authorization is never inferred from credentials.
func FromEnv() Registry {
	defs := []struct{ name, base, token, id, secret string }{
		{"diia", "CONNECTOR_DIIA_BASE_URL", "CONNECTOR_DIIA_TOKEN_URL", "CONNECTOR_DIIA_CLIENT_ID", "CONNECTOR_DIIA_CLIENT_SECRET"},
		{"nszu", "CONNECTOR_NSZU_BASE_URL", "CONNECTOR_NSZU_TOKEN_URL", "CONNECTOR_NSZU_CLIENT_ID", "CONNECTOR_NSZU_CLIENT_SECRET"},
		{"social_registry", "CONNECTOR_SOCIAL_REGISTRY_BASE_URL", "CONNECTOR_SOCIAL_REGISTRY_TOKEN_URL", "CONNECTOR_SOCIAL_REGISTRY_CLIENT_ID", "CONNECTOR_SOCIAL_REGISTRY_CLIENT_SECRET"},
		{"esoz", "CONNECTOR_ESOZ_BASE_URL", "CONNECTOR_ESOZ_TOKEN_URL", "CONNECTOR_ESOZ_CLIENT_ID", "CONNECTOR_ESOZ_CLIENT_SECRET"},
		{"veteran_registry", "CONNECTOR_VETERAN_REGISTRY_BASE_URL", "CONNECTOR_VETERAN_REGISTRY_TOKEN_URL", "CONNECTOR_VETERAN_REGISTRY_CLIENT_ID", "CONNECTOR_VETERAN_REGISTRY_CLIENT_SECRET"},
	}
	out := make([]Status, 0, len(defs))
	for _, d := range defs {
		base, token := strings.TrimSpace(os.Getenv(d.base)), strings.TrimSpace(os.Getenv(d.token))
		id, secret := strings.TrimSpace(os.Getenv(d.id)), strings.TrimSpace(os.Getenv(d.secret))
		configured := base != "" && token != "" && id != "" && secret != ""
		reason := "official endpoints and credentials not supplied"
		if configured {
			u1, e1 := url.ParseRequestURI(base)
			u2, e2 := url.ParseRequestURI(token)
			if e1 != nil || e2 != nil || u1.Scheme != "https" || u2.Scheme != "https" || u1.Hostname() == "" || u2.Hostname() == "" || u1.User != nil || u2.User != nil || u1.RawQuery != "" || strings.ContainsAny(base+token, "#") {
				configured = false
				reason = "endpoint URLs must be valid HTTPS URLs"
			} else {
				reason = "configuration present; authorization and API compatibility are not verified"
			}
		}
		out = append(out, Status{Name: d.name, Configured: configured, Ready: false, Reason: reason})
	}
	return Registry{items: out}
}
func (r Registry) Status() []Status { return r.items }

// OperatorAlerts is a separate, tenant-bound internal relay. Government
// data providers have no executable routes in this worker.
func OperatorAlerts(tenant string) (*Gateway, error) {
	if os.Getenv("HART_ALERTS_ENABLED") != "true" {
		return nil, nil
	}
	if tenant == "" || tenant != os.Getenv("HART_ALERTS_TENANT_ID") || os.Getenv("HART_ALERTS_APPROVED") != "true" {
		return nil, ErrGatewayDisabled
	}
	return NewGateway(ProviderConfig{Name: "operator_alerts", Enabled: true, Approved: true,
		BaseURL: os.Getenv("HART_ALERTS_BASE_URL"), TokenURL: os.Getenv("HART_ALERTS_TOKEN_URL"),
		ClientID: os.Getenv("HART_ALERTS_CLIENT_ID"), ClientSecret: os.Getenv("HART_ALERTS_CLIENT_SECRET")})
}
