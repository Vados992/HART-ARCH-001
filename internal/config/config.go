package config

import (
	"fmt"
	"net/url"
	"os"
	"strings"
)

type Config struct {
	Environment, Port, DatabaseURL, MigrationDatabaseURL, CORSOrigin                     string
	IntrospectionURL, OAuthClientID, OAuthClientSecret, ExpectedIssuer, ExpectedAudience string
}

func Load() (Config, error) {
	c := Config{
		Environment: strings.ToLower(get("APP_ENV", "development")), Port: get("PORT", "8080"),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")), MigrationDatabaseURL: strings.TrimSpace(os.Getenv("MIGRATIONS_DATABASE_URL")), CORSOrigin: get("CORS_ORIGIN", "http://localhost:3000"),
		IntrospectionURL:  strings.TrimSpace(os.Getenv("OAUTH2_INTROSPECTION_URL")),
		OAuthClientID:     strings.TrimSpace(os.Getenv("OAUTH2_CLIENT_ID")),
		OAuthClientSecret: strings.TrimSpace(os.Getenv("OAUTH2_CLIENT_SECRET")),
		ExpectedIssuer:    strings.TrimSpace(os.Getenv("OAUTH2_EXPECTED_ISSUER")),
		ExpectedAudience:  strings.TrimSpace(os.Getenv("OAUTH2_EXPECTED_AUDIENCE")),
	}
	if c.DatabaseURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required")
	}
	if c.IntrospectionURL != "" && (c.OAuthClientID == "" || c.OAuthClientSecret == "") {
		return Config{}, fmt.Errorf("introspection URL requires client ID and secret")
	}
	switch c.Environment {
	case "development", "test", "staging", "production":
	default:
		return Config{}, fmt.Errorf("unknown APP_ENV")
	}
	if c.Environment == "production" || c.Environment == "staging" {
		if c.IntrospectionURL == "" || c.OAuthClientID == "" || c.OAuthClientSecret == "" || c.ExpectedIssuer == "" || c.ExpectedAudience == "" {
			return Config{}, fmt.Errorf("production requires OIDC introspection URL, client credentials, expected issuer and audience")
		}
		idp, err := url.Parse(c.IntrospectionURL)
		if err != nil || idp.Scheme != "https" || idp.Host == "" || idp.User != nil {
			return Config{}, fmt.Errorf("production introspection endpoint must be HTTPS without userinfo")
		}
		db, err := url.Parse(c.DatabaseURL)
		if err != nil || (db.Scheme != "postgres" && db.Scheme != "postgresql") {
			return Config{}, fmt.Errorf("DATABASE_URL must be a PostgreSQL URL")
		}
		sslmode := db.Query().Get("sslmode")
		if sslmode != "verify-full" || len(db.Query()["sslmode"]) != 1 || db.Hostname() == "" {
			return Config{}, fmt.Errorf("production DATABASE_URL must use sslmode=verify-full")
		}
		origin, err := url.Parse(c.CORSOrigin)
		if err != nil || origin.Scheme != "https" || origin.Host == "" || origin.User != nil || origin.Path != "" || origin.RawQuery != "" || origin.Fragment != "" {
			return Config{}, fmt.Errorf("production CORS_ORIGIN must be one HTTPS origin")
		}
	}
	return c, nil
}
func get(k, d string) string {
	if v := strings.TrimSpace(os.Getenv(k)); v != "" {
		return v
	}
	return d
}
