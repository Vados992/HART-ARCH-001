package config

import (
	"fmt"
	"github.com/google/uuid"
	"net/url"
	"os"
	"regexp"
	"strings"
)

type Config struct {
	AllowedClients, Release                                                              string
	Environment, Port, DatabaseURL, MigrationDatabaseURL, CORSOrigin                     string
	IntrospectionURL, OAuthClientID, OAuthClientSecret, ExpectedIssuer, ExpectedAudience string
}

func Load() (Config, error) {
	c := Config{AllowedClients: get("OAUTH2_ALLOWED_CLIENTS", ""), Release: get("HART_RELEASE_ID", ""),
		Environment: strings.ToLower(get("APP_ENV", "")), Port: get("PORT", "8080"),
		DatabaseURL: strings.TrimSpace(os.Getenv("DATABASE_URL")), MigrationDatabaseURL: strings.TrimSpace(os.Getenv("MIGRATIONS_DATABASE_URL")), CORSOrigin: get("CORS_ORIGIN", "http://localhost:5173"),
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
		if !ValidRelease(c.Release) || c.MigrationDatabaseURL != "" {
			return Config{}, fmt.Errorf("require release UUID and isolated migration credentials")
		}
		for _, id := range strings.Split(c.AllowedClients, ",") {
			if !regexp.MustCompile(`^[a-zA-Z0-9._:-]{1,128}$`).MatchString(id) {
				return Config{}, fmt.Errorf("invalid authorized client list")
			}
		}
		issuer, e := url.Parse(c.ExpectedIssuer)
		if e != nil || issuer.Scheme != "https" || issuer.Hostname() == "" || issuer.User != nil || issuer.RawQuery != "" || issuer.Fragment != "" {
			return Config{}, fmt.Errorf("invalid issuer")
		}
		if c.IntrospectionURL == "" || c.OAuthClientID == "" || c.OAuthClientSecret == "" || c.ExpectedIssuer == "" || c.ExpectedAudience == "" {
			return Config{}, fmt.Errorf("production requires OIDC introspection URL, client credentials, expected issuer and audience")
		}
		idp, err := url.Parse(c.IntrospectionURL)
		if err != nil || idp.Scheme != "https" || idp.Host == "" || idp.User != nil {
			return Config{}, fmt.Errorf("production introspection endpoint must be HTTPS without userinfo")
		}
		if !VerifiedDB(c.DatabaseURL) {
			return Config{}, fmt.Errorf("restricted PostgreSQL TLS URL required")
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

func ValidRelease(v string) bool {
	id, e := uuid.Parse(v)
	return e == nil && id != uuid.Nil && id.String() == v
}
func VerifiedDB(raw string) bool {
	db, err := url.Parse(raw)
	if err != nil || (db.Scheme != "postgres" && db.Scheme != "postgresql") || db.Hostname() == "" || db.Fragment != "" {
		return false
	}
	q, err := url.ParseQuery(db.RawQuery)
	if err != nil || q.Get("sslmode") != "verify-full" {
		return false
	}
	for k, values := range q {
		switch k {
		case "sslmode", "sslrootcert", "sslcert", "sslkey", "connect_timeout", "application_name":
		default:
			return false
		}
		if len(values) != 1 {
			return false
		}
	}
	return true
}
