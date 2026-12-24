package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/auth"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/config"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/Vados992/HART-ARCH-001/internal/push"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
)

type mockExpo func(*http.Request) (*http.Response, error)

func (f mockExpo) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestVisitIsolationAndPhone(t *testing.T) {
	if os.Getenv("HART_TEST_DATABASE_URL") == "" || os.Getenv("HART_RUNTIME_DATABASE_URL") == "" {
		t.Skip("requires disposable database")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
	defer cancel()
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db, e := store.Open(ctx, os.Getenv("HART_TEST_DATABASE_URL"))
	must(e)
	defer db.Close()
	must(store.Migrate(ctx, db))
	pool, e := store.Open(ctx, os.Getenv("HART_RUNTIME_DATABASE_URL"))
	must(e)
	defer pool.Close()
	tenant, prefix := uuid.NewString(), uuid.NewString()
	ids := map[string]string{}
	for who, role := range map[string]string{"vet": "veteran", "other": "veteran", "doc": "clinician", "unassigned": "clinician", "foreign": "clinician", "psy": "psychologist", "admin": "admin", "worker": "sla_service", "audit": "auditor", "weak": "veteran", "coordinator": "coordinator"} {
		org := tenant
		if who == "foreign" {
			org = uuid.NewString()
		}
		ids[who] = uuid.NewString()
		_, e = db.Exec(ctx, "INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2,$3)", prefix+who, ids[who], org)
		must(e)
		_, e = db.Exec(ctx, "INSERT INTO authz.user_roles SELECT $1,id,$2 FROM authz.roles WHERE code=$3", ids[who], org, role)
		must(e)
	}
	idp := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		token := r.FormValue("token")
		amr := []string{"mfa"}
		if token == "weak" {
			amr = nil
		}
		json.NewEncoder(w).Encode(map[string]any{"active": ids[token] != "", "sub": prefix + token, "amr": amr, "exp": time.Now().Add(time.Hour).Unix()})
	}))
	defer idp.Close()
	h := New(pool, auth.NewIntrospector(config.Config{IntrospectionURL: idp.URL}, idp.Client()), connectors.Registry{}, slog.Default(), "")
	check := func(who, method, path, body string, want int) string {
		t.Helper()
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+who)
		req.Header.Set("X-Tenant-ID", tenant)
		req.Header.Set("X-Role", "clinician")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("%s %s %s: got %d want %d %s", who, method, path, w.Code, want, w.Body.String())
		}
		return w.Body.String()
	}
	t.Setenv("HART_CARE_SANDBOX_TENANT", "")
	check("vet", "GET", "/v1/clinical/visits", "", 503)
	t.Setenv("HART_CARE_SANDBOX_TENANT", tenant)
	t.Setenv("APP_ENV", "PRODUCTION")
	check("vet", "GET", "/v1/clinical/visits", "", 503)
	t.Setenv("APP_ENV", "test")
	t.Setenv("HART_PUSH_TENANT", tenant)
	t.Setenv("HART_PUSH_KEY", base64.StdEncoding.EncodeToString([]byte(strings.Repeat("x", 32))))
	var profile struct{ ID string }
	must(json.Unmarshal([]byte(check("vet", "PUT", "/v1/profile", `{"display_name":"Тест","preferred_language":"uk"}`, 200)), &profile))
	scoped := func(who, purpose, action string) authz.VerifiedContext {
		return authz.VerifiedContext{SubjectID: ids[who], TenantID: tenant, ExternalSubject: prefix + who, Purpose: purpose, Action: action, StepUpAuthenticated: true, RequestID: uuid.NewString()}
	}
	admin := scoped("admin", "administration", "request")
	provision, e := authz.BeginScopedTx(ctx, db, admin)
	must(e)
	for purpose, who := range map[string]string{"care_delivery": "doc", "psychological_support": "psy"} {
		_, e = provision.Exec(ctx, `INSERT INTO authz.care_routes VALUES($1,$2,$3,$4,now()+interval '60 days')`, tenant, profile.ID, purpose, ids[who])
		must(e)
	}
	must(provision.Commit(ctx))
	if os.Getenv("HART_DEVICE_CHECK") == "1" {
		cmdRoute := exec.CommandContext(ctx, "psql", "-X", os.Getenv("HART_TEST_DATABASE_URL"), "-v", "tenant_id="+tenant, "-v", "veteran_user_id="+ids["vet"], "-v", "specialist_id="+ids["doc"], "-v", "purpose=care_delivery", "-v", "expires_at="+time.Now().UTC().Add(60*24*time.Hour).Format(time.RFC3339), "-v", "change_ticket=test", "-f", "../../infra/db/route-care.sql")
		if out, err := cmdRoute.CombinedOutput(); err != nil {
			t.Fatalf("route script: %v %s", err, out)
		}

		srv := httptest.NewUnstartedServer(nil)
		srv.Config.Handler = New(pool, auth.NewIntrospector(config.Config{IntrospectionURL: idp.URL}, idp.Client()), connectors.Registry{}, slog.Default(), "http://"+srv.Listener.Addr().String())
		srv.Start()
		defer srv.Close()
		cmd := exec.CommandContext(ctx, "python3", "../../web/tests/devices.py", srv.URL)
		b, e := cmd.CombinedOutput()
		t.Log(string(b))
		must(e)
	}
	const phone = "/v1/phone"
	const binding = `{"token":"ExpoPushToken[synthetic_123456789]","consent":true}`
	check("weak", "PUT", phone, binding, 403)
	check("doc", "PUT", phone, binding, 403)
	check("vet", "PUT", phone, binding, 200)
	check("other", "PUT", phone, binding, 409)
	check("vet", "PUT", phone, `{"token":"invalid","consent":true}`, 422)
	check("vet", "PUT", phone, `{"token":"invalid","consent":false}`, 422)
	slot := time.Now().UTC().Truncate(time.Hour).Add(36 * time.Hour).Format(time.RFC3339)
	payload := fmt.Sprintf(`{"consent":"visit-v1","format":"remote","starts_at":"%s"}`, slot)
	for _, domain := range []struct{ zone, staff, wrong, purpose string }{{"clinical", "doc", "psy", "care_delivery"}, {"psychological", "psy", "doc", "psychological_support"}} {
		path := "/v1/" + domain.zone + "/visits"
		queue := path + "/assigned"
		for _, role := range []string{"admin", "audit", "coordinator", "vet", domain.wrong} {
			check(role, "GET", queue, "", 403)
		}
		check("weak", "GET", path, "", 403)
		check("foreign", "GET", queue, "", 503)
		check("vet", "POST", path, `{"notes":"test"}`, 400)
		check("other", "POST", path, payload, 409)
		check("vet", "POST", path, strings.Replace(payload, "visit-v1", "none", 1), 422)
		var v visit
		must(json.Unmarshal([]byte(check("vet", "POST", path, payload, 201)), &v))
		check("vet", "POST", path, payload, 409)
		if strings.Contains(check("other", "GET", path, "", 200), v.ID) || !strings.Contains(check(domain.staff, "GET", queue, "", 200), v.ID) {
			t.Fatal("visit scope")
		}
		for _, who := range []string{"admin", "other", "unassigned", "foreign", domain.staff} {
			scope := scoped(who, domain.purpose, "care_visit")
			if who == domain.staff {
				scope.StepUpAuthenticated = false
			}
			tx, e := authz.BeginScopedTx(ctx, pool, scope)
			must(e)
			var n int
			must(tx.QueryRow(ctx, "SELECT count(*) FROM "+domain.zone+".visits WHERE id=$1", v.ID).Scan(&n))
			if n != 0 {
				t.Fatal("RLS", who)
			}
			must(tx.Rollback(ctx))
		}
		if domain.zone == "clinical" {
			check("unassigned", "PATCH", queue+"/"+v.ID, `{"status":"confirmed"}`, 404)
		}
		check(domain.staff, "PATCH", queue+"/"+v.ID, `{"status":"confirmed"}`, 200)
		check(domain.staff, "PATCH", queue+"/"+v.ID, `{"status":"completed"}`, 409)
		check("other", "PATCH", path+"/"+v.ID, `{"status":"withdrawn"}`, 404)
		check("vet", "PATCH", path+"/"+v.ID, `{"status":"withdrawn"}`, 200)
		if strings.Contains(check(domain.staff, "GET", queue, "", 200), v.ID) {
			t.Fatal("withdrawal still visible")
		}
	}
	worker := scoped("worker", "case_management", "check_deadlines")
	sent, receipts := 0, 0
	t.Setenv("HART_PUSH_ENABLED", "true")
	t.Setenv("EXPO_ACCESS_TOKEN", "test")
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = mockExpo(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "exp.host" || r.URL.Scheme != "https" || r.Header.Get("Authorization") != "Bearer test" {
			t.Fatal("target")
		}
		data, e := io.ReadAll(r.Body)
		must(e)
		reply := ""
		switch r.URL.Path {
		case "/--/api/v2/push/send":
			var msg []map[string]any
			must(json.Unmarshal(data, &msg))
			if len(msg) != 1 || len(msg[0]) != 5 || msg[0]["body"] != "У кабінеті є оновлення." || msg[0]["to"] != "ExpoPushToken[synthetic_123456789]" {
				t.Fatal("unsafe payload")
			}
			sent++
			reply = fmt.Sprintf(`{"data":[{"status":"ok","id":"t%d"}]}`, sent)
		case "/--/api/v2/push/getReceipts":
			receipts++
			reply = `{"data":{"t1":{"status":"ok"},"t2":{"status":"ok"}}}`
		default:
			t.Fatal("unknown operation")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(reply))}, nil
	})
	must(push.Run(ctx, pool, worker))
	must(push.Run(ctx, pool, worker))
	if sent != 2 || receipts != 0 {
		t.Fatalf("expected two tickets, got %d, receipts %d", sent, receipts)
	}
	tx, e := authz.BeginScopedTx(ctx, pool, worker)
	must(e)
	_, e = tx.Exec(ctx, "UPDATE authz.push_jobs SET due=now() WHERE ticket IS NOT NULL")
	must(e)
	must(tx.Commit(ctx))
	must(push.Run(ctx, pool, worker))
	if sent != 2 || receipts != 2 {
		t.Fatal("receipt polling")
	}
	// Exercise a transient gateway failure, cooldown and invalidated device.
	http.DefaultTransport = old
	var retryVisit visit
	must(json.Unmarshal([]byte(check("vet", "POST", "/v1/clinical/visits", payload, 201)), &retryVisit))
	check("doc", "PATCH", "/v1/clinical/visits/assigned/"+retryVisit.ID, `{"status":"declined"}`, 200)
	retries := 0
	http.DefaultTransport = mockExpo(func(r *http.Request) (*http.Response, error) {
		retries++
		if retries == 1 {
			return &http.Response{StatusCode: 503, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(`{"data":[{"status":"error","details":{"error":"DeviceNotRegistered"}}]}`))}, nil
	})
	if push.Run(ctx, pool, worker) == nil {
		t.Fatal("503 was accepted")
	}
	must(push.Run(ctx, pool, worker))
	if retries != 1 {
		t.Fatal("no retry delay")
	}
	tx, e = authz.BeginScopedTx(ctx, pool, worker)
	must(e)
	_, e = tx.Exec(ctx, "UPDATE authz.push_jobs SET due=now() WHERE result IS NULL")
	must(e)
	must(tx.Commit(ctx))
	must(push.Run(ctx, pool, worker))
	if retries != 2 {
		t.Fatal("missing retry")
	}
	http.DefaultTransport = old
	tx, e = authz.BeginScopedTx(ctx, pool, worker)
	must(e)
	var devices int
	must(tx.QueryRow(ctx, "SELECT count(*) FROM authz.phones").Scan(&devices))
	must(tx.Commit(ctx))
	if devices != 0 {
		t.Fatal("unregistered phone retained")
	}
	check("vet", "PUT", phone, binding, 200)
	check("vet", "DELETE", phone, "", 200)
	tx, e = authz.BeginScopedTx(ctx, db, admin)
	must(e)
	_, e = tx.Exec(ctx, "UPDATE authz.care_routes SET expires_at=now() WHERE purpose='care_delivery' AND veteran_id=$1", profile.ID)
	must(e)
	must(tx.Commit(ctx))
	if strings.Contains(check("doc", "GET", "/v1/clinical/visits/assigned", "", 200), retryVisit.ID) {
		t.Fatal("expired relationship retained")
	}
	check("vet", "POST", "/v1/clinical/visits", payload, 409)
	check("vet", "GET", "/v1/analytics/summary", "", 403)
	check("admin", "GET", "/v1/analytics/summary", "", 200)
	check("audit", "GET", "/v1/analytics/summary", "", 200)
	check("doc", "GET", "/v1/analytics/summary", "", 403)
	tx, e = authz.BeginScopedTx(ctx, pool, worker)
	must(e)
	defer tx.Rollback(ctx)
	var n int
	must(tx.QueryRow(ctx, "SELECT count(*) FROM authz.push_jobs").Scan(&n))
	if n != 0 {
		t.Fatal("jobs outlived consent")
	}
}
