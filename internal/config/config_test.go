package config

import "testing"

func setProductionEnv(t *testing.T) {
	t.Helper()
	t.Setenv("APP_ENV", "production")
	t.Setenv("DATABASE_URL", "postgres://hart_runtime:secret@db.example:5432/hart?sslmode=verify-full")
	t.Setenv("OAUTH2_INTROSPECTION_URL", "https://idp.example/introspect")
	t.Setenv("OAUTH2_CLIENT_ID", "hart-client")
	t.Setenv("OAUTH2_CLIENT_SECRET", "test-secret")
	t.Setenv("OAUTH2_EXPECTED_ISSUER", "https://idp.example")
	t.Setenv("OAUTH2_EXPECTED_AUDIENCE", "hart-api")
	t.Setenv("CORS_ORIGIN", "https://app.example")
}

func TestProductionConfigurationRequiresVerifiedIdentityAndTLS(t *testing.T) {
	setProductionEnv(t)
	if _, err := Load(); err != nil {
		t.Fatalf("valid production configuration rejected: %v", err)
	}
}
func TestProductionConfigurationRejectsMissingIssuer(t *testing.T) {
	setProductionEnv(t)
	t.Setenv("OAUTH2_EXPECTED_ISSUER", "")
	if _, err := Load(); err == nil {
		t.Fatal("missing expected issuer was accepted")
	}
}
func TestProductionConfigurationRejectsDisabledDatabaseTLS(t *testing.T) {
	setProductionEnv(t)
	t.Setenv("DATABASE_URL", "postgres://hart_runtime:secret@db.example:5432/hart?sslmode=disable")
	if _, err := Load(); err == nil {
		t.Fatal("disabled database TLS was accepted")
	}
}
func TestProductionConfigurationRejectsHTTPIdentityProvider(t *testing.T) {
	setProductionEnv(t)
	t.Setenv("OAUTH2_INTROSPECTION_URL", "http://idp.example/introspect")
	if _, err := Load(); err == nil {
		t.Fatal("HTTP identity-provider endpoint was accepted")
	}
}
