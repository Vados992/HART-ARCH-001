package httpapi

import (
	"context"
	"encoding/json"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/deadlines"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/auth"
	"github.com/Vados992/HART-ARCH-001/internal/config"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
)

func TestRegistrationAndManualReview(t *testing.T) {
	if os.Getenv("HART_TEST_DATABASE_URL") == "" || os.Getenv("HART_RUNTIME_DATABASE_URL") == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	owner, e := store.Open(ctx, os.Getenv("HART_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	if e = store.Migrate(ctx, owner); e != nil {
		t.Fatal(e)
	}
	pool, e := store.Open(ctx, os.Getenv("HART_RUNTIME_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	tenant, other, prefix := uuid.NewString(), uuid.NewString(), uuid.NewString()
	var reviewerID string
	for _, v := range []struct{ who, tenant, role string }{{"operator", tenant, "registration_operator"}, {"operator2", tenant, "registration_operator"}, {"weakStaff", tenant, "registration_operator"}, {"foreign", other, "registration_operator"}, {"admin", tenant, "admin"}, {"disabled", tenant, "veteran"}} {
		user := uuid.NewString()
		if v.who == "operator" {
			reviewerID = user
		}
		if _, e = owner.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id,active) VALUES($1,$2,$3,$4)`, prefix+v.who, user, v.tenant, v.who != "disabled"); e != nil {
			t.Fatal(e)
		}
		if _, e = owner.Exec(ctx, `INSERT INTO authz.user_roles SELECT $1,id,$2 FROM authz.roles WHERE code=$3`, user, v.tenant, v.role); e != nil {
			t.Fatal(e)
		}
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.FormValue("token")
		amr := []string{"mfa"}
		if strings.HasPrefix(token, "weak") {
			amr = nil
		}
		json.NewEncoder(w).Encode(map[string]any{"active": true, "sub": prefix + token, "amr": amr, "exp": time.Now().Add(time.Hour).Unix()})
	}))
	defer provider.Close()
	api := func(tenant string) http.Handler {
		t.Setenv("HART_REGISTRATION_TENANT_ID", tenant)
		return New(pool, auth.NewIntrospector(config.Config{IntrospectionURL: provider.URL}, provider.Client()), connectors.FromEnv(), slog.New(slog.NewTextHandler(io.Discard, nil)), "")
	}
	handler := api("")
	call := func(who, method, path, body string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.Header.Set("Authorization", "Bearer "+who)
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, r)
		return rec
	}
	check := func(who, method, path, body string, code int) string {
		t.Helper()
		rec := call(who, method, path, body)
		if rec.Code != code {
			t.Fatalf("%s %s %s got %d: %s", who, method, path, rec.Code, rec.Body.String())
		}
		return rec.Body.String()
	}
	const mine = "/v1/registration"
	const queue = "/v1/operator/registrations"
	const request = `{"previous_attempt":0}`
	check("new", "GET", mine, "", 503)
	handler = api(tenant)
	check("new", "GET", "/v1/me", "", 403)
	check("weak", "POST", mine, request, 403)
	check("disabled", "POST", mine, request, 409)
	check("new", "POST", mine, `{"previous_attempt":0,"role":"admin"}`, 400)
	check("new", "POST", mine, `{"previous_attempt":0,"tenant_id":"x"}`, 400)
	check("new", "POST", mine, request+request, 400)
	check("new", "GET", mine, "", 200)
	parse := func(b string) enrollment {
		var v enrollment
		if err := json.Unmarshal([]byte(b), &v); err != nil {
			t.Fatal(err)
		}
		return v
	}
	t.Setenv("HART_PUSH_TENANT", tenant)
	t.Setenv("HART_PUSH_KEY", "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=")
	check("operator", "PUT", "/v1/phone", `{"token":"ExpoPushToken[operator_abcdefghijk]","consent":true}`, 200)
	check("operator2", "PUT", "/v1/phone", `{"token":"ExpoPushToken[operator_second_device]","consent":true}`, 200)
	check("operator", "GET", "/v1/connectors/status", "", 200)
	a := parse(check("new", "POST", mine, request, 200))
	if a.ID == "" || len(a.Challenge) != 12 || a.Status != "pending" || a.Attempt != 1 {
		t.Fatal("missing registration")
	}
	if parse(check("new", "POST", mine, request, 200)).ID != a.ID {
		t.Fatal("duplicate")
	}
	if parse(check("another", "GET", mine, "", 200)).Status != "none" {
		t.Fatal("applicant isolation")
	}
	for _, who := range []string{"foreign", "admin", "weakStaff", "new"} {
		check(who, "GET", queue, "", 403)
	}
	check("operator", "GET", "/v1/cases", "", 403)
	listing := check("operator", "GET", queue, "", 200)
	if !strings.Contains(listing, a.ID) || strings.Contains(listing, a.Challenge) || strings.Contains(listing, prefix) {
		t.Fatal("unexpected operator projection")
	}
	worker := authz.VerifiedContext{SubjectID: uuid.NewString(), TenantID: tenant, ExternalSubject: prefix + "worker", Purpose: "case_management", Action: "check_deadlines", RequestID: uuid.NewString()}
	t.Run("QueueRelay", func(t *testing.T) {
		if _, err := owner.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2,$3)`, worker.ExternalSubject, worker.SubjectID, tenant); err != nil {
			t.Fatal(err)
		}
		if _, err := owner.Exec(ctx, `INSERT INTO authz.user_roles SELECT $1,id,$2 FROM authz.roles WHERE code='sla_service'`, worker.SubjectID, tenant); err != nil {
			t.Fatal(err)
		}
		jobs, err := authz.BeginScopedTx(ctx, pool, worker)
		if err != nil {
			t.Fatal(err)
		}
		var scheduled int
		err = jobs.QueryRow(ctx, "SELECT count(DISTINCT phone) FROM authz.push_jobs WHERE alert IS NOT NULL AND due>now()+interval '23 hours'").Scan(&scheduled)
		_ = jobs.Rollback(ctx)
		if err != nil || scheduled != 2 {
			t.Fatalf("expected 2 scheduled operator pushes, got %d: %v", scheduled, err)
		}
		var attempts atomic.Int32
		var key atomic.Value
		relay := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/token" {
				if u, p, ok := r.BasicAuth(); !ok || u != "client" || p != "test" {
					t.Error("wrong relay credentials")
				}
				io.WriteString(w, `{"access_token":"synthetic","token_type":"Bearer","expires_in":120}`)
				return
			}
			payload, _ := io.ReadAll(r.Body)
			if r.URL.Path != "/v1/operator-alerts" || r.Method != "POST" || string(payload) != `{"type":"registration_review_due","version":1}` || r.Header.Get("Authorization") != "Bearer synthetic" {
				t.Error("invalid relay request")
			}
			k := r.Header.Get("Idempotency-Key")
			if k == "" || k == a.ID {
				t.Error("unsafe event ID")
			}
			if attempts.Add(1) == 1 {
				key.Store(k)
				w.WriteHeader(503)
				return
			}
			if key.Load() != k {
				t.Error("retry must retain event ID")
			}
			w.WriteHeader(204)
		}))
		defer relay.Close()
		g, err := connectors.NewGateway(connectors.ProviderConfig{Name: "test", BaseURL: relay.URL, TokenURL: relay.URL + "/token", HTTPClient: relay.Client(), ClientSecret: "test", ClientID: "client", Enabled: true, Approved: true})
		if err != nil {
			t.Fatal(err)
		}
		send := func() (bool, error) { return deadlines.DispatchOne(ctx, pool, worker, g) }
		due := func() {
			tx, e := authz.BeginScopedTx(ctx, pool, worker)
			if e != nil {
				t.Fatal(e)
			}
			defer tx.Rollback(context.Background())
			if tag, err := tx.Exec(ctx, `UPDATE authz.operator_alerts SET available_at=now()-interval '1 second' WHERE registration_id=$1`, a.ID); err != nil || tag.RowsAffected() != 1 {
				t.Fatal("adjust fixture", err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatal(err)
			}
		}
		if sent, e := send(); e != nil || sent {
			t.Fatal("premature", e)
		}
		due()
		wrong := worker
		wrong.TenantID = other
		if sent, e := deadlines.DispatchOne(ctx, pool, wrong, g); e != nil || sent || attempts.Load() != 0 {
			t.Fatal("tenant scope", e)
		}
		if sent, e := send(); e == nil || sent || attempts.Load() != 1 {
			t.Fatal("expected 503", e)
		}
		if sent, e := send(); e != nil || sent || attempts.Load() != 1 {
			t.Fatal("cooldown", e)
		}
		due()
		if sent, e := send(); e != nil || !sent {
			t.Fatal("acknowledgement", e)
		}
		due()
		if sent, e := send(); e != nil || sent || attempts.Load() != 2 {
			t.Fatal("duplicate", e)
		}
	})

	target := queue + "/" + a.ID + "/decision"
	const decline = `{"status":"declined","manual_check":true,"reason":"incomplete"}`
	check("admin", "POST", target, decline, 403)
	check("operator", "POST", target, `{"status":"declined","manual_check":true}`, 422)
	handler = api(other)
	check("foreign", "POST", target, decline, 404)
	if strings.Contains(check("foreign", "GET", queue, "", 200), a.ID) {
		t.Fatal("cross-tenant listing")
	}
	handler = api(tenant)
	check("operator", "POST", target, decline, 200)
	if parse(check("new", "GET", mine, "", 200)).Reason != "incomplete" {
		t.Fatal("missing reason")
	}
	check("new", "GET", "/v1/me", "", 403)
	check("new", "POST", mine, request, 409)
	b := parse(check("new", "POST", mine, `{"previous_attempt":1}`, 200))
	if b.ID == a.ID || b.Challenge == a.Challenge || b.Attempt != 2 {
		t.Fatal("appeal must be independent")
	}
	check("operator", "POST", target, decline, 404)
	target = queue + "/" + b.ID + "/decision"
	approve := func(s string) string { return `{"manual_check":true,"status":"approved","challenge":"` + s + `"}` }
	check("operator", "POST", target, approve(a.Challenge), 404)
	if _, e := owner.Exec(ctx, `UPDATE authz.short_proofs SET expires=now()-interval '1 second' WHERE target_id=$1`, b.ID); e != nil {
		t.Fatal(e)
	}
	check("operator", "POST", target, approve(b.Challenge), 404)
	fresh := parse(check("new", "GET", mine, "", 200))
	if fresh.Challenge == b.Challenge || len(fresh.Challenge) != 12 || fresh.ID != b.ID {
		t.Fatal("expired challenge not renewed")
	}
	b = fresh
	codes := make(chan int, 2)
	for _, who := range []string{"operator", "operator2"} {
		go func(who string) { codes <- call(who, "POST", target, approve(b.Challenge)).Code }(who)
	}
	x, y := <-codes, <-codes
	if !((x == 200 && y == 404) || (x == 404 && y == 200)) {
		t.Fatalf("concurrent decisions %d %d", x, y)
	}
	me := check("new", "GET", "/v1/me", "", 200)
	if !strings.Contains(me, `"roles":["veteran"]`) || !strings.Contains(me, tenant) {
		t.Fatal("unexpected access")
	}
	check("new", "GET", queue, "", 403)
	check("new", "PUT", "/v1/profile", `{"display_name":"Тест","preferred_language":"uk"}`, 200)
	check("new", "GET", "/v1/profile", "", 200)
	read, e := authz.BeginScopedTx(ctx, owner, authz.VerifiedContext{SubjectID: reviewerID, TenantID: tenant, ExternalSubject: prefix + "operator", Purpose: "administration", Action: "registration_review", StepUpAuthenticated: true, RequestID: uuid.NewString()})
	if e != nil {
		t.Fatal(e)
	}
	defer read.Rollback(context.Background())
	var alerts int
	if err := read.QueryRow(ctx, `SELECT count(*) FROM authz.operator_alerts WHERE tenant_id=$1`, tenant).Scan(&alerts); err != nil || alerts != 0 {
		t.Fatal("pending alert after decision", err)
	}
	jobs, err := authz.BeginScopedTx(ctx, pool, worker)
	if err != nil {
		t.Fatal(err)
	}
	var left int
	err = jobs.QueryRow(ctx, "SELECT count(*) FROM authz.push_jobs WHERE alert IS NOT NULL").Scan(&left)
	_ = jobs.Rollback(ctx)
	if err != nil || left != 0 {
		t.Fatal("pending push after decision", left, err)
	}
	var events int
	if err := read.QueryRow(ctx, `SELECT count(*) FROM authz.verification_events WHERE tenant_id=$1`, tenant).Scan(&events); err != nil || events != 4 {
		t.Fatalf("verification history %d %v", events, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE authz.registrations SET status='approved'`); err == nil {
		t.Fatal("direct changes allowed")
	}
	if _, err := pool.Exec(ctx, `SELECT challenge FROM authz.registrations`); err == nil {
		t.Fatal("direct access to challenge")
	}

	if os.Getenv("HART_WEB_CHECK") == "1" {
		t.Run("Portal", func(t *testing.T) {
			server := httptest.NewServer(handler)
			defer server.Close()
			cmd := exec.CommandContext(ctx, "node", "tests/registration.mjs")
			cmd.Dir = "../../web"
			cmd.Env = append(os.Environ(), "HART_WEB_TEST_API="+server.URL)
			b, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, b)
			}
			t.Log(string(b))
		})
	}
}
