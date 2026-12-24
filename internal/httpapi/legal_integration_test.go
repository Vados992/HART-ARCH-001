package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/auth"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/config"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestLegalMatterWorkflowRequiresAssignmentAndPurpose(t *testing.T) {
	migrationDSN, runtimeDSN := os.Getenv("HART_TEST_DATABASE_URL"), os.Getenv("HART_RUNTIME_DATABASE_URL")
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

	tenant := uuid.NewString()
	type identity struct{ subject, user, profile string }
	veteran := identity{"legal-veteran-" + uuid.NewString(), uuid.NewString(), uuid.NewString()}
	advisor := identity{"legal-advisor-" + uuid.NewString(), uuid.NewString(), ""}
	coordinator := identity{"legal-coordinator-" + uuid.NewString(), uuid.NewString(), ""}
	outsider := identity{"legal-outsider-" + uuid.NewString(), uuid.NewString(), ""}
	for _, v := range []identity{veteran, advisor, coordinator, outsider} {
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, v.subject, v.user, tenant); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []struct{ user, code string }{{outsider.user, "veteran"}, {veteran.user, "veteran"}, {advisor.user, "legal_advisor"}, {coordinator.user, "coordinator"}} {
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.roles(code,description) VALUES($1,$1) ON CONFLICT(code) DO NOTHING`, role.code); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code=$3 ON CONFLICT DO NOTHING`, role.user, tenant, role.code); err != nil {
			t.Fatal(err)
		}
	}

	profileTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: veteran.user, TenantID: tenant, ExternalSubject: veteran.subject, Purpose: "self_access", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if err := profileTx.QueryRow(ctx, `INSERT INTO veteran.profiles(user_id,tenant_id,display_name,preferred_language) VALUES($1::uuid,$2::uuid,'Legal Test Veteran','en') RETURNING id::text`, veteran.user, tenant).Scan(&veteran.profile); err != nil {
		_ = profileTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := profileTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse introspection form: %v", err)
		}
		var subject string
		switch r.Form.Get("token") {
		case "fixture-vet-a":
			subject = veteran.subject
		case "fixture-law-b":
			subject = advisor.subject
		case "fixture-coord-d":
			subject = coordinator.subject
		case "fixture-other-c":
			subject = outsider.subject
		}
		if subject == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"active": true, "sub": subject, "exp": time.Now().Add(time.Minute).Unix()})
	}))
	defer provider.Close()
	verifier := auth.NewIntrospector(config.Config{IntrospectionURL: provider.URL, OAuthClientID: "test", OAuthClientSecret: strings.Repeat("test-", 8)}, provider.Client())
	handler := New(runtime, verifier, connectors.Registry{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "")
	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	created := call(http.MethodPost, "/v1/legal/matters", "fixture-vet-a", `{"matter_code":"employment_rights"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("veteran legal intake failed: %d %s", created.Code, created.Body.String())
	}
	var matter legalMatter
	if err := json.Unmarshal(created.Body.Bytes(), &matter); err != nil {
		t.Fatal(err)
	}
	if matter.Status != "submitted" || matter.ID == "" {
		t.Fatalf("unexpected legal matter: %+v", matter)
	}
	listed := call(http.MethodGet, "/v1/legal/matters", "fixture-vet-a", "")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), matter.ID) {
		t.Fatalf("veteran could not list own legal matter: %d %s", listed.Code, listed.Body.String())
	}
	unassigned := call(http.MethodGet, "/v1/legal/assigned", "fixture-law-b", "")
	if unassigned.Code != http.StatusOK || strings.Contains(unassigned.Body.String(), matter.ID) {
		t.Fatalf("unassigned advisor saw legal matter: %d %s", unassigned.Code, unassigned.Body.String())
	}
	coordinatorRead := call(http.MethodGet, "/v1/legal/matters", "fixture-coord-d", "")
	if coordinatorRead.Code != http.StatusForbidden || strings.Contains(coordinatorRead.Body.String(), matter.ID) {
		t.Fatalf("coordinator must not receive general legal matter access: %d %s", coordinatorRead.Code, coordinatorRead.Body.String())
	}
	coordinatorScopedTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: coordinator.user, TenantID: tenant, ExternalSubject: coordinator.subject, Purpose: "legal_assistance", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	var coordinatorVisible int
	if err := coordinatorScopedTx.QueryRow(ctx, `SELECT count(*) FROM legal.matters`).Scan(&coordinatorVisible); err != nil {
		_ = coordinatorScopedTx.Rollback(ctx)
		t.Fatal(err)
	}
	if coordinatorVisible != 0 {
		_ = coordinatorScopedTx.Rollback(ctx)
		t.Fatalf("coordinator saw %d legal matters outside assignment action", coordinatorVisible)
	}
	if err := coordinatorScopedTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	assignmentQueue := call(http.MethodGet, "/v1/legal/assignment-queue", "fixture-coord-d", "")
	if assignmentQueue.Code != http.StatusOK || !strings.Contains(assignmentQueue.Body.String(), matter.ID) {
		t.Fatalf("coordinator legal assignment queue failed: %d %s", assignmentQueue.Code, assignmentQueue.Body.String())
	}
	assignmentBody := `{"user_id":"` + advisor.user + `"}`
	assignment := call(http.MethodPost, "/v1/legal/matters/"+matter.ID+"/assign", "fixture-coord-d", assignmentBody)
	if assignment.Code != http.StatusOK {
		t.Fatalf("coordinator legal assignment failed: %d %s", assignment.Code, assignment.Body.String())
	}
	queueAfterAssignment := call(http.MethodGet, "/v1/legal/assignment-queue", "fixture-coord-d", "")
	if queueAfterAssignment.Code != http.StatusOK || strings.Contains(queueAfterAssignment.Body.String(), matter.ID) {
		t.Fatalf("assigned legal matter remained in unassigned queue: %d %s", queueAfterAssignment.Code, queueAfterAssignment.Body.String())
	}
	assigned := call(http.MethodGet, "/v1/legal/assigned", "fixture-law-b", "")
	if assigned.Code != http.StatusOK || !strings.Contains(assigned.Body.String(), matter.ID) {
		t.Fatalf("assigned advisor cannot see matter: %d %s", assigned.Code, assigned.Body.String())
	}
	advanced := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-law-b", `{"status":"under_review"}`)
	if advanced.Code != http.StatusOK {
		t.Fatalf("assigned advisor could not advance matter: %d %s", advanced.Code, advanced.Body.String())
	}
	withdrawnTooEarly := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-vet-a", `{"status":"withdrawn"}`)
	if withdrawnTooEarly.Code != http.StatusConflict {
		t.Fatalf("veteran should not withdraw while under review: %d %s", withdrawnTooEarly.Code, withdrawnTooEarly.Body.String())
	}
	awaiting := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-law-b", `{"status":"awaiting_information"}`)
	if awaiting.Code != http.StatusOK {
		t.Fatalf("advisor awaiting-information transition failed: %d %s", awaiting.Code, awaiting.Body.String())
	}
	withdrawn := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-vet-a", `{"status":"withdrawn"}`)
	if withdrawn.Code != http.StatusOK {
		t.Fatalf("veteran withdrawal failed: %d %s", withdrawn.Code, withdrawn.Body.String())
	}
	outsiderAccess := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-other-c", `{"status":"resolved"}`)
	if outsiderAccess.Code != http.StatusNotFound {
		t.Fatalf("unrelated identity should not access matter: %d %s", outsiderAccess.Code, outsiderAccess.Body.String())
	}
}
