package auth

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/config"
)

func TestIntrospectorAcceptsActiveTokenAndReturnsScopes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method=%s", r.Method)
		}
		user, pass, ok := r.BasicAuth()
		if !ok || user != "client" || pass != "secret" {
			t.Errorf("missing introspection client authentication")
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.Form.Get("token") != "opaque-token" {
			t.Errorf("unexpected token form value")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(fmt.Sprintf(`{"active":true,"sub":"subject-123","iss":"https://issuer.example","aud":["hart-api"],"scope":"openid profile","exp":%d}`, time.Now().Add(time.Minute).Unix())))
	}))
	defer server.Close()
	i := &Introspector{endpoint: server.URL, clientID: "client", clientSecret: "secret", issuer: "https://issuer.example", audience: "hart-api", client: server.Client()}
	got, err := i.Verify(context.Background(), "opaque-token")
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "subject-123" || len(got.Scopes) != 2 || got.Scopes[0] != "openid" {
		t.Fatalf("unexpected principal: %+v", got)
	}
}

func TestIntrospectorRejectsInvalidTokenClaims(t *testing.T) {
	tests := []struct{ name, body string }{
		{"inactive", `{"active":false,"sub":"subject"}`},
		{"missing subject", `{"active":true}`},
		{"expired", fmt.Sprintf(`{"active":true,"sub":"subject","exp":%d}`, time.Now().Add(-time.Minute).Unix())},
		{"wrong issuer", `{"active":true,"sub":"subject","iss":"https://wrong.example","aud":"hart-api"}`},
		{"wrong audience", `{"active":true,"sub":"subject","iss":"https://issuer.example","aud":"other-api"}`},
		{"malformed", `{"active":`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(tt.body))
			}))
			defer server.Close()
			i := &Introspector{endpoint: server.URL, clientID: "client", clientSecret: "secret", issuer: "https://issuer.example", audience: "hart-api", client: server.Client()}
			if _, err := i.Verify(context.Background(), "opaque"); err == nil {
				t.Fatal("expected invalid token to be rejected")
			}
		})
	}
}

func TestIntrospectorFailsClosedWhenUnavailableOrNonOK(t *testing.T) {
	i := &Introspector{}
	if _, err := i.Verify(context.Background(), "opaque"); err != ErrUnavailable {
		t.Fatalf("expected ErrUnavailable, got %v", err)
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "unavailable", http.StatusServiceUnavailable)
	}))
	defer server.Close()
	i = &Introspector{endpoint: server.URL, clientID: "client", clientSecret: "secret", client: server.Client()}
	if _, err := i.Verify(context.Background(), "opaque"); err != ErrUnavailable {
		t.Fatalf("expected ErrUnavailable for provider outage, got %v", err)
	}
	unauthorized := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { http.Error(w, "invalid", http.StatusUnauthorized) }))
	defer unauthorized.Close()
	i.endpoint = unauthorized.URL
	i.client = unauthorized.Client()
	if _, err := i.Verify(context.Background(), "opaque"); err != ErrUnauthorized {
		t.Fatalf("expected ErrUnauthorized for rejected token, got %v", err)
	}
	if strings.TrimSpace(ErrUnauthorized.Error()) == "" {
		t.Fatal("authorization error must be descriptive")
	}
}

func TestIntrospectorDoesNotFollowRedirects(t *testing.T) {
	var attackerCalls int
	attacker := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { attackerCalls++ }))
	defer attacker.Close()
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, wreq *http.Request) {
		w.Header().Set("Location", attacker.URL+"/collect")
		w.WriteHeader(http.StatusFound)
	}))
	defer provider.Close()
	i := NewIntrospector(config.Config{IntrospectionURL: provider.URL, OAuthClientID: "client", OAuthClientSecret: "secret"}, provider.Client())
	if _, err := i.Verify(context.Background(), "opaque-token"); err != ErrUnauthorized {
		t.Fatalf("redirect response should be rejected, got %v", err)
	}
	if attackerCalls != 0 {
		t.Fatal("introspection client followed redirect")
	}
}

func TestDeployedIntrospectionRequiresMFAAndExpiry(t *testing.T) {
	now := time.Now().Unix()
	valid := fmt.Sprintf(`,"exp":%d,"iat":%d,"auth_time":%d,"client_id":"web","amr":["mfa"]`, now+300, now, now-30)
	for _, test := range []struct {
		name, extra string
		ok          bool
	}{
		{"missing MFA", `,"exp":4102444800`, false},
		{"password only", `,"exp":4102444800,"amr":["pwd"]`, false},
		{"missing expiry", `,"amr":["mfa"]`, false},
		{"verified", valid, true},
		{"future", valid + fmt.Sprintf(`,"nbf":%d`, now+300), false},
		{"other client", strings.Replace(valid, "web", "mobile", 1), false},
		{"stale login", strings.Replace(valid, fmt.Sprint(now-30), fmt.Sprint(now-930), 1), false},
		{"too long", strings.Replace(valid, fmt.Sprint(now+300), fmt.Sprint(now+1800), 1), false},
		{"no second factor", strings.Replace(valid, "mfa", "pwd", 1), false},
		{"extra JSON", valid + "}{", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				fmt.Fprintf(w, `{"active":true,"sub":"x","iss":"issuer","aud":"api"%s}`, test.extra)
			}))
			defer server.Close()
			v := NewIntrospector(config.Config{Environment: "production", AllowedClients: "web", IntrospectionURL: server.URL, ExpectedIssuer: "issuer", ExpectedAudience: "api"}, server.Client())
			p, err := v.Verify(context.Background(), "synthetic")
			if (err == nil) != test.ok || p.MFA != test.ok {
				t.Fatalf("got %v %v", p, err)
			}
		})
	}
}
