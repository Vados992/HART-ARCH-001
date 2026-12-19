package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/auth"
	"github.com/Vados992/HART-ARCH-001/internal/config"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestVerifiedIdentityMiddlewareUsesScopedTransaction(t *testing.T) {
	migrationDSN := os.Getenv("HART_TEST_DATABASE_URL")
	runtimeDSN := os.Getenv("HART_RUNTIME_DATABASE_URL")
	if migrationDSN == "" || runtimeDSN == "" {
		t.Skip("PostgreSQL test roles are not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	migrator, err := pgxpool.New(ctx, migrationDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer migrator.Close()
	if err := store.Migrate(ctx, migrator); err != nil {
		t.Fatal(err)
	}
	runtime, err := pgxpool.New(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()

	subject := "middleware-integration-" + uuid.NewString()
	userID, tenantID := uuid.NewString(), uuid.NewString()
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, subject, userID, tenantID); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.roles(code,description) VALUES('veteran','Veteran user') ON CONFLICT(code) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='veteran'`, userID, tenantID); err != nil {
		t.Fatal(err)
	}

	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("introspection method = %s", r.Method)
		}
		username, password, ok := r.BasicAuth()
		if !ok || username != "hart-test-client" || password != "hart-test-secret" {
			t.Errorf("introspection client authentication missing")
		}
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse form: %v", err)
		}
		if r.Form.Get("token") != "test-access-token" {
			t.Errorf("unexpected access token")
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "sub": subject, "scope": "openid profile", "exp": time.Now().Add(time.Minute).Unix()})
	}))
	defer provider.Close()
	verifier := auth.NewIntrospector(config.Config{IntrospectionURL: provider.URL, OAuthClientID: "hart-test-client", OAuthClientSecret: "hart-test-secret"}, provider.Client())
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	handler := New(runtime, verifier, connectors.Registry{}, logger, "")
	ready := httptest.NewRecorder()
	handler.ServeHTTP(ready, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if ready.Code != http.StatusOK {
		t.Fatalf("readiness with migrated database and runtime role: %d %s", ready.Code, ready.Body.String())
	}
	req := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	req.Header.Set("Authorization", "Bearer test-access-token")
	req.Header.Set("X-Request-ID", "middleware-request-"+uuid.NewString())
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	if recorder.Code != http.StatusOK {
		t.Fatalf("expected authenticated request to succeed, status=%d body=%s", recorder.Code, recorder.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &payload); err != nil {
		t.Fatal(err)
	}
	if payload["subject"] != subject || payload["user_id"] != userID || payload["tenant_id"] != tenantID {
		t.Fatalf("response does not contain mapped principal: %#v", payload)
	}

	// The same middleware must reject an inactive token rather than falling back to
	// caller-supplied identity headers or an unverified session.
	inactive := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprint(w, `{"active":false}`)
	}))
	defer inactive.Close()
	inactiveVerifier := auth.NewIntrospector(config.Config{IntrospectionURL: inactive.URL, OAuthClientID: "hart-test-client", OAuthClientSecret: "hart-test-secret"}, inactive.Client())
	denied := New(runtime, inactiveVerifier, connectors.Registry{}, logger, "")
	badReq := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
	badReq.Header.Set("Authorization", "Bearer invalid-token")
	badReq.Header.Set("X-HART-User-ID", uuid.NewString())
	badReq.Header.Set("X-HART-Tenant-ID", uuid.NewString())
	badRecorder := httptest.NewRecorder()
	denied.ServeHTTP(badRecorder, badReq)
	if badRecorder.Code != http.StatusUnauthorized {
		t.Fatalf("unverified identity headers must not authenticate; status=%d body=%s", badRecorder.Code, badRecorder.Body.String())
	}

	if _, err := migrator.Exec(ctx, `DELETE FROM authz.user_roles WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	revoked := httptest.NewRecorder()
	handler.ServeHTTP(revoked, req)
	if revoked.Code != 403 {
		t.Fatalf("expected immediate denial on role removal, got %d", revoked.Code)
	}
	if _, err := migrator.Exec(ctx, `UPDATE authz.identities SET active=false WHERE user_id=$1`, userID); err != nil {
		t.Fatal(err)
	}
	revoked = httptest.NewRecorder()
	handler.ServeHTTP(revoked, req)
	if revoked.Code != 403 || !strings.Contains(revoked.Body.String(), "identity_not_provisioned") {
		t.Fatalf("identity still active: %d", revoked.Code)
	}
}
