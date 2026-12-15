package connectors

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

func TestGatewayUsesOAuthBearerAndCachesToken(t *testing.T) {
	var tokenCalls, apiCalls atomic.Int32
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			tokenCalls.Add(1)
			user, pass, ok := r.BasicAuth()
			if !ok || user != "client" || pass != "secret" {
				t.Errorf("OAuth client authentication missing")
			}
			if err := r.ParseForm(); err != nil {
				t.Errorf("parse form: %v", err)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "opaque-provider-token", "token_type": "Bearer", "expires_in": 3600})
		case "/api/v1/services":
			apiCalls.Add(1)
			if r.Header.Get("Authorization") != "Bearer opaque-provider-token" {
				t.Errorf("bearer token missing")
			}
			if r.Header.Get("X-Request-ID") != "req-1" {
				t.Errorf("request id missing")
			}
			if r.Header.Get("Idempotency-Key") != "idem-1" {
				t.Errorf("idempotency key missing")
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"ok":true}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()
	g, err := NewGateway(ProviderConfig{Name: "test", BaseURL: server.URL + "/api", TokenURL: server.URL + "/token", ClientID: "client", ClientSecret: "secret", Enabled: true, Approved: true, HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		res, err := g.Do(context.Background(), http.MethodGet, "/v1/services", "req-1", "idem-1", nil)
		if err != nil {
			t.Fatal(err)
		}
		if res.StatusCode != 200 {
			t.Fatalf("status=%d", res.StatusCode)
		}
	}
	if tokenCalls.Load() != 1 || apiCalls.Load() != 2 {
		t.Fatalf("unexpected call counts token=%d api=%d", tokenCalls.Load(), apiCalls.Load())
	}
}

func TestGatewayFailsClosedAndRejectsUnsafeTargets(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { t.Fatal("disabled gateway must not make network calls") }))
	defer server.Close()
	g, err := NewGateway(ProviderConfig{Name: "disabled", BaseURL: server.URL, TokenURL: server.URL + "/token", ClientID: "client", ClientSecret: "secret", HTTPClient: server.Client()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := g.Do(context.Background(), http.MethodGet, "/v1/test", "req", "", nil); err != ErrGatewayDisabled {
		t.Fatalf("expected disabled error, got %v", err)
	}
	g.cfg.Enabled = true
	g.cfg.Approved = true
	for _, path := range []string{"https://attacker.example/steal", "//attacker.example/steal", "/../admin", "/v1/../../admin"} {
		if _, err := g.Do(context.Background(), http.MethodGet, path, "req", "", nil); err != ErrUnsafeTarget {
			t.Fatalf("path %q was not rejected: %v", path, err)
		}
	}
	if _, err := g.Do(context.Background(), http.MethodGet, "/v1/test", "req", "", []byte(strings.Repeat("x", (1<<20)+1))); err == nil {
		t.Fatal("oversized request body was accepted")
	}
}

func TestGatewayDoesNotFollowRedirects(t *testing.T) {
	var attackerCalls atomic.Int32
	attacker := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { attackerCalls.Add(1) }))
	defer attacker.Close()
	var tokenCalls atomic.Int32
	provider := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/token" {
			tokenCalls.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{"access_token": "opaque-provider-token", "token_type": "Bearer", "expires_in": 300})
			return
		}
		w.Header().Set("Location", attacker.URL+"/collect")
		w.WriteHeader(http.StatusFound)
	}))
	defer provider.Close()
	g, err := NewGateway(ProviderConfig{Name: "redirect-test", BaseURL: provider.URL, TokenURL: provider.URL + "/token", ClientID: "client", ClientSecret: "secret", Enabled: true, Approved: true, HTTPClient: provider.Client()})
	if err != nil {
		t.Fatal(err)
	}
	res, err := g.Do(context.Background(), http.MethodGet, "/resource", "req-redirect", "", nil)
	if err == nil || res.StatusCode != http.StatusFound {
		t.Fatalf("expected un-followed redirect, status=%d err=%v", res.StatusCode, err)
	}
	if attackerCalls.Load() != 0 {
		t.Fatal("gateway followed provider redirect")
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("expected one token request, got %d", tokenCalls.Load())
	}
}
