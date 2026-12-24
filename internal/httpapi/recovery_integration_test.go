package httpapi

import (
	"context"
	"encoding/json"
	"github.com/Vados992/HART-ARCH-001/internal/deadlines"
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

func TestRecoveryPlanWorkflowIsTenantScoped(t *testing.T) {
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

	type identity struct{ subject, user, tenant, profile string }
	a := identity{"recovery-veteran-" + uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	b := identity{"recovery-outsider-" + uuid.NewString(), uuid.NewString(), uuid.NewString(), uuid.NewString()}
	advisorSubject, advisorUser := "legal-advisor-"+uuid.NewString(), uuid.NewString()
	coordinatorSubject, coordinatorUser := "case-coordinator-"+uuid.NewString(), uuid.NewString()
	workerSubject, workerUser := "case-social-worker-"+uuid.NewString(), uuid.NewString()
	verifierSubject, verifierUser := "partner-registry-verifier-"+uuid.NewString(), uuid.NewString()
	publisherSubject, publisherUser := "employment-opportunity-publisher-"+uuid.NewString(), uuid.NewString()
	for _, v := range []*identity{&a, &b} {
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, v.subject, v.user, v.tenant); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='veteran'`, v.user, v.tenant); err != nil {
			t.Fatal(err)
		}
		profileTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: v.user, TenantID: v.tenant, ExternalSubject: v.subject, Purpose: "self_access", RequestID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		if err := profileTx.QueryRow(ctx, `INSERT INTO veteran.profiles(user_id,tenant_id,display_name,preferred_language) VALUES($1::uuid,$2::uuid,'Test Veteran','en') RETURNING id::text`, v.user, v.tenant).Scan(&v.profile); err != nil {
			_ = profileTx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := profileTx.Commit(ctx); err != nil {
			t.Fatal(err)
		}

	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, advisorSubject, advisorUser, a.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='legal_advisor'`, advisorUser, a.tenant); err != nil {
		t.Fatal(err)
	}
	for _, staff := range []struct{ subject, user, role string }{{coordinatorSubject, coordinatorUser, "coordinator"}, {workerSubject, workerUser, "social_worker"}} {
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, staff.subject, staff.user, a.tenant); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code=$3`, staff.user, a.tenant, staff.role); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, verifierSubject, verifierUser, a.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='partner_verifier'`, verifierUser, a.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, publisherSubject, publisherUser, a.tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='opportunity_publisher'`, publisherUser, a.tenant); err != nil {
		t.Fatal(err)
	}
	assignmentSeedTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: coordinatorUser, TenantID: a.tenant, ExternalSubject: coordinatorSubject, Purpose: "case_management", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := assignmentSeedTx.Exec(ctx, `INSERT INTO authz.veteran_assignments(veteran_id,user_id,tenant_id,relationship,active) VALUES($1::uuid,$2::uuid,$3::uuid,'legal_assistance',true)`, a.profile, advisorUser, a.tenant); err != nil {
		_ = assignmentSeedTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := assignmentSeedTx.Exec(ctx, `INSERT INTO authz.veteran_assignments(veteran_id,user_id,tenant_id,relationship,active) VALUES($1::uuid,$2::uuid,$3::uuid,'case_management',true)`, a.profile, coordinatorUser, a.tenant); err != nil {
		_ = assignmentSeedTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := assignmentSeedTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	provider := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Errorf("parse introspection form: %v", err)
		}
		token := r.Form.Get("token")
		subject := ""
		switch token {
		case "fixture-a", "fixture-no-mfa":
			subject = a.subject
		case "fixture-b":
			subject = b.subject
		case "fixture-law":
			subject = advisorSubject
		case "fixture-coord":
			subject = coordinatorSubject
		case "fixture-worker":
			subject = workerSubject
		case "fixture-partner-verifier":
			subject = verifierSubject
		}
		if subject == "" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"amr": map[bool][]string{true: {"mfa"}}[token != "fixture-no-mfa"], "active": true, "sub": subject, "exp": time.Now().Add(time.Minute).Unix()})
	}))
	defer provider.Close()
	verifier := auth.NewIntrospector(config.Config{IntrospectionURL: provider.URL, OAuthClientID: "test", OAuthClientSecret: strings.Repeat("test-", 8)}, provider.Client())
	handler := NewWithProtection(runtime, verifier, connectors.Registry{}, slog.New(slog.NewTextHandler(io.Discard, nil)), "", testKeys(t), "")

	call := func(method, path, token, body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(method, path, strings.NewReader(body))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Idempotency-Key", "test-request-key")
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}
	for _, method := range []string{"PUT", "GET"} {
		body := ""
		if method == "PUT" {
			body = `{"display_name":"Synthetic Name","preferred_language":"uk"}`
		}
		w := call(method, "/v1/profile", "fixture-a", body)
		if w.Code != 200 || !strings.Contains(w.Body.String(), "Synthetic Name") {
			t.Fatalf("profile %s %d %s", method, w.Code, w.Body.String())
		}
	}
	publisherTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: publisherUser, TenantID: a.tenant, ExternalSubject: publisherSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	var opportunityID, draftOpportunityID string
	err = publisherTx.QueryRow(ctx, `INSERT INTO employment.opportunities(tenant_id,title,description,active)
 VALUES($1::uuid,'Community Outreach Coordinator','Support community services and referrals.',false) RETURNING id::text`, a.tenant).Scan(&opportunityID)
	if err != nil {
		_ = publisherTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := publisherTx.Exec(ctx, `UPDATE employment.opportunities SET active=true WHERE id=$1::uuid`, opportunityID); err != nil {
		_ = publisherTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := publisherTx.QueryRow(ctx, `INSERT INTO employment.opportunities(tenant_id,title,description,active)
 VALUES($1::uuid,'Draft Opportunity','Not yet published.',false) RETURNING id::text`, a.tenant).Scan(&draftOpportunityID); err != nil {
		_ = publisherTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := publisherTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	deniedOpportunityTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: a.user, TenantID: a.tenant, ExternalSubject: a.subject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedOpportunityTx.Exec(ctx, `INSERT INTO employment.opportunities(tenant_id,title,description,active) VALUES($1::uuid,'Untrusted Posting','',false)`, a.tenant); err == nil {
		_ = deniedOpportunityTx.Rollback(ctx)
		t.Fatal("veteran must not publish employment opportunities")
	}
	_ = deniedOpportunityTx.Rollback(ctx)
	deniedPublisherTenantTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: publisherUser, TenantID: a.tenant, ExternalSubject: publisherSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedPublisherTenantTx.Exec(ctx, `UPDATE employment.opportunities SET tenant_id=$2::uuid WHERE id=$1::uuid`, opportunityID, b.tenant); err == nil {
		_ = deniedPublisherTenantTx.Rollback(ctx)
		t.Fatal("publisher must not change opportunity tenant")
	}
	_ = deniedPublisherTenantTx.Rollback(ctx)
	partnerTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: verifierUser, TenantID: a.tenant, ExternalSubject: verifierSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	var organizationID string
	err = partnerTx.QueryRow(ctx, "INSERT INTO partners.organizations(tenant_id,name,service_types) VALUES($1::uuid,'Verified Community Partner',ARRAY['social','legal']::text[]) RETURNING id::text", a.tenant).Scan(&organizationID)
	if err != nil {
		_ = partnerTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := partnerTx.Exec(ctx, "UPDATE partners.organizations SET verified_at=now() WHERE id=$1::uuid", organizationID); err != nil {
		_ = partnerTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := partnerTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	{
		consent := call(http.MethodGet, "/v1/partners/referral-consent", "fixture-a", "")
		if consent.Code != http.StatusOK || !strings.Contains(consent.Body.String(), partnerReferralConsentVersion) {
			t.Fatalf("partner referral consent unavailable: %d %s", consent.Code, consent.Body.String())
		}
		directory := call(http.MethodGet, "/v1/partners/organizations?service_type=social", "fixture-a", "")
		if directory.Code != http.StatusOK || !strings.Contains(directory.Body.String(), organizationID) {
			t.Fatalf("verified partner directory unavailable: %d %s", directory.Code, directory.Body.String())
		}
		referralBody := "{\"organization_id\":\"" + organizationID + "\",\"service_type\":\"social\",\"consent_version\":\"" + partnerReferralConsentVersion + "\",\"accepted\":true}"
		referral := call(http.MethodPost, "/v1/partners/referrals", "fixture-a", referralBody)
		if referral.Code != http.StatusCreated || !strings.Contains(referral.Body.String(), "\"external_delivery\":false") {
			t.Fatalf("partner referral creation failed or delivery boundary missing: %d %s", referral.Code, referral.Body.String())
		}
		var referralPayload map[string]any
		if err := json.Unmarshal(referral.Body.Bytes(), &referralPayload); err != nil {
			t.Fatal(err)
		}
		referralObject, ok := referralPayload["referral"].(map[string]any)
		if !ok {
			t.Fatalf("partner referral object missing: %#v", referralPayload)
		}
		referralID, ok := referralObject["id"].(string)
		if !ok || referralID == "" {
			t.Fatalf("partner referral id missing: %#v", referralObject)
		}
		referralList := call(http.MethodGet, "/v1/partners/referrals", "fixture-a", "")
		if referralList.Code != http.StatusOK || !strings.Contains(referralList.Body.String(), referralID) {
			t.Fatalf("partner referral list failed: %d %s", referralList.Code, referralList.Body.String())
		}
		referralWithdrawn := call(http.MethodPatch, "/v1/partners/referrals/"+referralID, "fixture-a", "{\"status\":\"withdrawn\"}")
		if referralWithdrawn.Code != http.StatusOK {
			t.Fatalf("partner referral withdrawal failed: %d %s", referralWithdrawn.Code, referralWithdrawn.Body.String())
		}
	}

	t.Run("ConcurrentRetryAndDocumentExample", func(t *testing.T) {
		ch := make(chan *httptest.ResponseRecorder, 8)
		for n := 0; n < 8; n++ {
			go func() {
				req := httptest.NewRequest("POST", "/v1/cases", strings.NewReader(`{"category":"SOCIAL_SUPPORT","summary":"Потрібна консультація щодо соціальних послуг","preferred_contact":"IN_APP"}`))
				req.Header.Set("Authorization", "Bearer fixture-a")
				req.Header.Set("Idempotency-Key", "parallel-create")
				rec := httptest.NewRecorder()
				handler.ServeHTTP(rec, req)
				ch <- rec
			}()
		}
		created := 0
		id := ""
		for n := 0; n < 8; n++ {
			rec := <-ch
			if rec.Code == 201 {
				created++
			} else if rec.Code != 200 {
				t.Fatalf("concurrent retry: %d %s", rec.Code, rec.Body)
			}
			var x struct {
				ID string `json:"case_id"`
			}
			if json.Unmarshal(rec.Body.Bytes(), &x) != nil || x.ID == "" || (id != "" && id != x.ID) {
				t.Fatalf("inconsistent case ID %s", rec.Body)
			}
			id = x.ID
		}
		if created != 1 {
			t.Fatalf("created %d cases", created)
		}
	})
	caseCreated := call(http.MethodPost, "/v1/cases", "fixture-a", `{"title":"Benefits navigation request","description":"Request help understanding available support","category":"social"}`)
	if caseCreated.Code != http.StatusCreated {
		t.Fatalf("case creation failed: %d %s", caseCreated.Code, caseCreated.Body.String())
	}
	var caseRecord caseItem
	if err := json.Unmarshal(caseCreated.Body.Bytes(), &caseRecord); err != nil {
		t.Fatal(err)
	}
	t.Run("AttachmentAccessAndScan", func(t *testing.T) { verifyDocuments(t, handler, caseRecord.ID) })
	post := func(title string) *httptest.ResponseRecorder {
		return call("POST", "/v1/cases", "fixture-a", `{"title":"`+title+`","description":"Request help understanding available support","category":"social"}`)
	}
	if r := post("Benefits navigation request"); r.Code != 200 || !strings.Contains(r.Body.String(), caseRecord.ID) {
		t.Fatalf("replay: %d %s", r.Code, r.Body)
	}
	if r := post("Other request"); r.Code != 409 {
		t.Fatalf("conflicting key: %d", r.Code)
	}
	patch := func(token, body string, want int) {
		r := call("PATCH", "/v1/cases/"+caseRecord.ID+"/status", token, body)
		if r.Code != want {
			t.Fatalf("%s %s: %d %s want %d", token, body, r.Code, r.Body, want)
		}
	}
	patch("fixture-a", `{"status":"closed"}`, 409)
	patch("fixture-coord", `{"status":"review","priority":"P1"}`, 200)
	t.Run("DeadlineOnceAndScopedInbox", func(t *testing.T) {
		user, sub := uuid.NewString(), "sla-"+uuid.NewString()
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2,$3)`, sub, user, a.tenant); err != nil {
			t.Fatal(err)
		}
		v := authz.VerifiedContext{SubjectID: user, ExternalSubject: sub, TenantID: a.tenant, Purpose: "case_management", Action: "check_deadlines", RequestID: uuid.NewString()}
		if _, err := deadlines.Sweep(ctx, runtime, v); err == nil {
			t.Fatal("worker without role allowed")
		}
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1,id,$2 FROM authz.roles WHERE code='sla_service'`, user, a.tenant); err != nil {
			t.Fatal(err)
		}
		for _, want := range []int64{1, 0} {
			if n, err := deadlines.Sweep(ctx, runtime, v); err != nil || n != want {
				t.Fatalf("deadline inserts %d want %d err %v", n, want, err)
			}
		}
		if r := call("GET", "/v1/notifications", "fixture-a", ""); r.Code != 200 || !strings.Contains(r.Body.String(), `"event":"E1"`) {
			t.Fatalf("missing deadline event: %s", r.Body)
		}
		if r := call("GET", "/v1/notifications", "fixture-b", ""); r.Code != 200 || strings.Contains(r.Body.String(), caseRecord.ID) {
			t.Fatalf("cross-organization event: %s", r.Body)
		}
	})
	coordinatorQueue := call(http.MethodGet, "/v1/cases", "fixture-coord", "")
	if coordinatorQueue.Code != http.StatusOK || !strings.Contains(coordinatorQueue.Body.String(), caseRecord.ID) {
		t.Fatalf("coordinator queue did not include tenant case: %d %s", coordinatorQueue.Code, coordinatorQueue.Body.String())
	}
	mismatchBody := "{\"user_id\":\"" + advisorUser + "\",\"relationship\":\"legal_assistance\"}"
	mismatch := call(http.MethodPost, "/v1/cases/"+caseRecord.ID+"/assign", "fixture-coord", mismatchBody)
	if mismatch.Code != http.StatusConflict {
		t.Fatalf("legal assignment to social case should be rejected: %d %s", mismatch.Code, mismatch.Body.String())
	}
	assignmentBody := "{\"user_id\":\"" + workerUser + "\",\"relationship\":\"social_support\"}"
	assignedCase := call(http.MethodPost, "/v1/cases/"+caseRecord.ID+"/assign", "fixture-coord", assignmentBody)
	if assignedCase.Code != http.StatusOK {
		t.Fatalf("case assignment failed: %d %s", assignedCase.Code, assignedCase.Body.String())
	}
	workerQueue := call(http.MethodGet, "/v1/cases", "fixture-worker", "")
	if workerQueue.Code != http.StatusOK || !strings.Contains(workerQueue.Body.String(), caseRecord.ID) {
		t.Fatalf("assigned worker cannot see case: %d %s", workerQueue.Code, workerQueue.Body.String())
	}
	patch("fixture-worker", `{"status":"in_progress"}`, 200)
	patch("fixture-worker", `{"status":"waiting"}`, 409)
	caseWaiting := call(http.MethodPatch, "/v1/cases/"+caseRecord.ID+"/status", "fixture-worker", `{"status":"waiting","follow_up_at":"`+time.Now().Add(time.Hour).UTC().Format(time.RFC3339)+`"}`)
	if caseWaiting.Code != http.StatusOK {
		t.Fatalf("assigned worker status update failed: %d %s", caseWaiting.Code, caseWaiting.Body.String())
	}
	ownerCannotResolve := call(http.MethodPatch, "/v1/cases/"+caseRecord.ID+"/status", "fixture-a", `{"status":"resolved"}`)
	if ownerCannotResolve.Code != http.StatusConflict {
		t.Fatalf("veteran must not resolve own case: %d %s", ownerCannotResolve.Code, ownerCannotResolve.Body.String())
	}
	patch("fixture-coord", `{"status":"in_progress","reason":"partner_declined"}`, 200)
	patch("fixture-coord", `{"status":"resolved","outcome":"achieved","result_note":"test"}`, 409)
	if r := call("POST", "/v1/cases/"+caseRecord.ID+"/assign", "fixture-coord", assignmentBody); r.Code != 200 {
		t.Fatalf("alternative assignment failed: %s", r.Body)
	}
	patch("fixture-worker", `{"status":"in_progress"}`, 200)
	patch("fixture-coord", `{"status":"resolved"}`, 409)
	coordinatorResolve := call(http.MethodPatch, "/v1/cases/"+caseRecord.ID+"/status", "fixture-coord", `{"status":"resolved","outcome":"achieved","result_note":"Support confirmed"}`)
	if coordinatorResolve.Code != http.StatusOK {
		t.Fatalf("coordinator case resolution failed: %d %s", coordinatorResolve.Code, coordinatorResolve.Body.String())
	}
	ownerClose := call(http.MethodPatch, "/v1/cases/"+caseRecord.ID+"/status", "fixture-a", `{"status":"closed"}`)
	if ownerClose.Code != http.StatusOK {
		t.Fatalf("veteran case closure failed: %d %s", ownerClose.Code, ownerClose.Body.String())
	}
	if r := call("GET", "/v1/cases/"+caseRecord.ID, "fixture-a", ""); r.Code != 200 || !strings.Contains(r.Body.String(), "partner_declined") {
		t.Fatalf("history %d %s", r.Code, r.Body)
	}
	if r := call("GET", "/v1/cases/"+caseRecord.ID, "fixture-b", ""); r.Code != 404 {
		t.Fatalf("outsider got case: %d", r.Code)
	}
	if r := call("GET", "/v1/cases/"+caseRecord.ID, "fixture-worker", ""); r.Code != 404 {
		t.Fatalf("former handler sees closed case %d", r.Code)
	}
	checkTx, e := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: a.user, TenantID: a.tenant, ExternalSubject: a.subject, Purpose: "case_management", RequestID: uuid.NewString()})
	if e != nil {
		t.Fatal(e)
	}
	var encrypted bool
	e = checkTx.QueryRow(ctx, `SELECT title LIKE 'hart:1:%' AND description LIKE 'hart:1:%' AND result_note LIKE 'hart:1:%' AND request_key<>'test-request-key' AND EXISTS(SELECT FROM veteran.profiles WHERE display_name LIKE 'hart:1:%' AND user_id=$2) FROM public.support_cases WHERE id=$1`, caseRecord.ID, a.user).Scan(&encrypted)
	_ = checkTx.Rollback(ctx)
	if e != nil || !encrypted || !strings.Contains(ownerClose.Body.String(), "Support confirmed") {
		t.Fatalf("at rest or readback failed %v", e)
	}
	outsiderCase := call(http.MethodPatch, "/v1/cases/"+caseRecord.ID+"/status", "fixture-b", `{"status":"closed"}`)
	if outsiderCase.Code != http.StatusNotFound {
		t.Fatalf("unrelated tenant must not see case: %d %s", outsiderCase.Code, outsiderCase.Body.String())
	}

	created := call(http.MethodPost, "/v1/recovery/plans", "fixture-a", `{"goals":["mobility","employment","housing"]}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("create failed: %d %s", created.Code, created.Body.String())
	}
	var plan recoveryPlan
	if err := json.Unmarshal(created.Body.Bytes(), &plan); err != nil {
		t.Fatal(err)
	}
	if plan.ID == "" || plan.Status != "draft" || len(plan.Goals) != 3 {
		t.Fatalf("unexpected plan response: %+v", plan)
	}

	listed := call(http.MethodGet, "/v1/recovery/plans", "fixture-a", "")
	if listed.Code != http.StatusOK || !strings.Contains(listed.Body.String(), plan.ID) {
		t.Fatalf("owner cannot list own plan: %d %s", listed.Code, listed.Body.String())
	}

	activated := call(http.MethodPatch, "/v1/recovery/plans/"+plan.ID, "fixture-a", `{"status":"active"}`)
	if activated.Code != http.StatusOK {
		t.Fatalf("valid transition failed: %d %s", activated.Code, activated.Body.String())
	}
	recoveryQueue := call(http.MethodGet, "/v1/recovery/assigned", "fixture-coord", "")
	if recoveryQueue.Code != http.StatusOK || !strings.Contains(recoveryQueue.Body.String(), plan.ID) {
		t.Fatalf("assigned coordinator recovery queue failed: %d %s", recoveryQueue.Code, recoveryQueue.Body.String())
	}
	coordinatorPause := call(http.MethodPatch, "/v1/recovery/assigned/"+plan.ID+"/status", "fixture-coord", `{"status":"paused"}`)
	if coordinatorPause.Code != http.StatusOK {
		t.Fatalf("coordinator recovery pause failed: %d %s", coordinatorPause.Code, coordinatorPause.Body.String())
	}
	veteranResume := call(http.MethodPatch, "/v1/recovery/plans/"+plan.ID, "fixture-a", `{"status":"active"}`)
	if veteranResume.Code != http.StatusOK {
		t.Fatalf("veteran recovery resume failed: %d %s", veteranResume.Code, veteranResume.Body.String())
	}
	invalid := call(http.MethodPatch, "/v1/recovery/plans/"+plan.ID, "fixture-a", `{"status":"draft"}`)
	if invalid.Code != http.StatusConflict {
		t.Fatalf("invalid transition should be rejected: %d %s", invalid.Code, invalid.Body.String())
	}

	outsider := call(http.MethodPatch, "/v1/recovery/plans/"+plan.ID, "fixture-b", `{"status":"completed"}`)
	if outsider.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant plan should be hidden: %d %s", outsider.Code, outsider.Body.String())
	}
	outsiderList := call(http.MethodGet, "/v1/recovery/plans", "fixture-b", "")
	if outsiderList.Code != http.StatusOK || strings.Contains(outsiderList.Body.String(), plan.ID) {
		t.Fatalf("cross-tenant plan leaked: %d %s", outsiderList.Code, outsiderList.Body.String())
	}

	socialCreated := call(http.MethodPost, "/v1/social/applications", "fixture-a", `{"service_code":"benefits_navigation"}`)
	if socialCreated.Code != http.StatusCreated {
		t.Fatalf("social application create failed: %d %s", socialCreated.Code, socialCreated.Body.String())
	}
	var application socialApplication
	if err := json.Unmarshal(socialCreated.Body.Bytes(), &application); err != nil {
		t.Fatal(err)
	}
	if application.Status != "submitted" || application.ServiceCode != "benefits_navigation" {
		t.Fatalf("unexpected social application: %+v", application)
	}
	socialList := call(http.MethodGet, "/v1/social/applications", "fixture-a", "")
	if socialList.Code != http.StatusOK || !strings.Contains(socialList.Body.String(), application.ID) {
		t.Fatalf("social application list failed: %d %s", socialList.Code, socialList.Body.String())
	}
	assignedSocial := call(http.MethodGet, "/v1/social/assigned", "fixture-worker", "")
	if assignedSocial.Code != http.StatusOK || !strings.Contains(assignedSocial.Body.String(), application.ID) {
		t.Fatalf("assigned social worker queue failed: %d %s", assignedSocial.Code, assignedSocial.Body.String())
	}
	staffReview := call(http.MethodPatch, "/v1/social/assigned/"+application.ID+"/status", "fixture-worker", `{"status":"under_review"}`)
	if staffReview.Code != http.StatusOK {
		t.Fatalf("social worker review transition failed: %d %s", staffReview.Code, staffReview.Body.String())
	}
	withdrawn := call(http.MethodPatch, "/v1/social/applications/"+application.ID, "fixture-a", `{"status":"withdrawn"}`)
	if withdrawn.Code != http.StatusOK {
		t.Fatalf("social application withdrawal failed: %d %s", withdrawn.Code, withdrawn.Body.String())
	}
	repeatedWithdrawal := call(http.MethodPatch, "/v1/social/applications/"+application.ID, "fixture-a", `{"status":"withdrawn"}`)
	if repeatedWithdrawal.Code != http.StatusConflict {
		t.Fatalf("repeated withdrawal should be rejected: %d %s", repeatedWithdrawal.Code, repeatedWithdrawal.Body.String())
	}

	opportunities := call(http.MethodGet, "/v1/employment/opportunities", "fixture-a", "")
	if opportunities.Code != http.StatusOK || !strings.Contains(opportunities.Body.String(), "Community Outreach Coordinator") || strings.Contains(opportunities.Body.String(), "Draft Opportunity") {
		t.Fatalf("employment directory should expose only active opportunities: %d %s", opportunities.Code, opportunities.Body.String())
	}
	employmentConsent := call(http.MethodGet, "/v1/employment/consent", "fixture-a", "")
	if employmentConsent.Code != http.StatusOK || !strings.Contains(employmentConsent.Body.String(), "not sent to the employer") {
		t.Fatalf("employment consent disclosure missing: %d %s", employmentConsent.Code, employmentConsent.Body.String())
	}
	noEmploymentConsent := call(http.MethodPost, "/v1/employment/applications", "fixture-a", `{"opportunity_id":"`+opportunityID+`","consent_version":"1.0","accepted":false}`)
	if noEmploymentConsent.Code != http.StatusBadRequest {
		t.Fatalf("employment application without consent should fail: %d %s", noEmploymentConsent.Code, noEmploymentConsent.Body.String())
	}
	inactiveEmployment := call(http.MethodPost, "/v1/employment/applications", "fixture-a", `{"opportunity_id":"`+draftOpportunityID+`","consent_version":"1.0","accepted":true}`)
	if inactiveEmployment.Code != http.StatusNotFound {
		t.Fatalf("draft opportunity must not accept applications: %d %s", inactiveEmployment.Code, inactiveEmployment.Body.String())
	}
	employmentCreated := call(http.MethodPost, "/v1/employment/applications", "fixture-a", `{"opportunity_id":"`+opportunityID+`","consent_version":"1.0","accepted":true}`)
	if employmentCreated.Code != http.StatusCreated || !strings.Contains(employmentCreated.Body.String(), `"external_delivery":false`) {
		t.Fatalf("employment application create failed: %d %s", employmentCreated.Code, employmentCreated.Body.String())
	}
	var employmentEnvelope struct {
		Application employmentApplication `json:"application"`
	}
	if err := json.Unmarshal(employmentCreated.Body.Bytes(), &employmentEnvelope); err != nil {
		t.Fatal(err)
	}
	employmentApp := employmentEnvelope.Application
	if employmentApp.ID == "" || employmentApp.Status != "submitted" || employmentApp.OpportunityTitle != "Community Outreach Coordinator" {
		t.Fatalf("unexpected employment application: %+v", employmentApp)
	}
	employmentList := call(http.MethodGet, "/v1/employment/applications", "fixture-a", "")
	if employmentList.Code != http.StatusOK || !strings.Contains(employmentList.Body.String(), employmentApp.ID) {
		t.Fatalf("employment application list failed: %d %s", employmentList.Code, employmentList.Body.String())
	}
	crossTenantEmployment := call(http.MethodGet, "/v1/employment/applications", "fixture-b", "")
	if crossTenantEmployment.Code != http.StatusOK || strings.Contains(crossTenantEmployment.Body.String(), employmentApp.ID) {
		t.Fatalf("cross-tenant employment application leaked: %d %s", crossTenantEmployment.Code, crossTenantEmployment.Body.String())
	}
	delistOpportunityTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: publisherUser, TenantID: a.tenant, ExternalSubject: publisherSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := delistOpportunityTx.Exec(ctx, `UPDATE employment.opportunities SET active=false WHERE id=$1::uuid`, opportunityID); err != nil {
		_ = delistOpportunityTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := delistOpportunityTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	employmentWithdrawn := call(http.MethodPatch, "/v1/employment/applications/"+employmentApp.ID, "fixture-a", `{"status":"withdrawn"}`)
	if employmentWithdrawn.Code != http.StatusOK {
		t.Fatalf("employment application withdrawal failed after delisting: %d %s", employmentWithdrawn.Code, employmentWithdrawn.Body.String())
	}
	employmentWithdrawnAgain := call(http.MethodPatch, "/v1/employment/applications/"+employmentApp.ID, "fixture-a", `{"status":"withdrawn"}`)
	if employmentWithdrawnAgain.Code != http.StatusConflict {
		t.Fatalf("repeated employment withdrawal should fail: %d %s", employmentWithdrawnAgain.Code, employmentWithdrawnAgain.Body.String())
	}

	legalCreated := call(http.MethodPost, "/v1/legal/matters", "fixture-a", `{"matter_code":"benefits_appeal"}`)
	if legalCreated.Code != http.StatusCreated {
		t.Fatalf("legal matter create failed: %d %s", legalCreated.Code, legalCreated.Body.String())
	}
	var matter legalMatter
	if err := json.Unmarshal(legalCreated.Body.Bytes(), &matter); err != nil {
		t.Fatal(err)
	}
	if matter.MatterCode != "benefits_appeal" || matter.Status != "submitted" {
		t.Fatalf("unexpected legal matter: %+v", matter)
	}
	legalAssignmentBody := "{\"user_id\":\"" + advisorUser + "\"}"
	coordinatorAssignment := call(http.MethodPost, "/v1/legal/matters/"+matter.ID+"/assign", "fixture-coord", legalAssignmentBody)
	if coordinatorAssignment.Code != http.StatusOK {
		t.Fatalf("coordinator legal assignment failed: %d %s", coordinatorAssignment.Code, coordinatorAssignment.Body.String())
	}
	advisorQueue := call(http.MethodGet, "/v1/legal/assigned", "fixture-law", "")
	if advisorQueue.Code != http.StatusOK || !strings.Contains(advisorQueue.Body.String(), matter.ID) {
		t.Fatalf("assigned legal advisor queue failed: %d %s", advisorQueue.Code, advisorQueue.Body.String())
	}
	advisorReview := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-law", `{"status":"awaiting_information"}`)
	if advisorReview.Code != http.StatusOK {
		t.Fatalf("assigned advisor status transition failed: %d %s", advisorReview.Code, advisorReview.Body.String())
	}
	ownerWithdraw := call(http.MethodPatch, "/v1/legal/matters/"+matter.ID, "fixture-a", `{"status":"withdrawn"}`)
	if ownerWithdraw.Code != http.StatusOK {
		t.Fatalf("veteran withdrawal failed: %d %s", ownerWithdraw.Code, ownerWithdraw.Body.String())
	}

	consent := call(http.MethodGet, "/v1/partners/referral-consent", "fixture-a", "")
	if consent.Code != http.StatusOK || !strings.Contains(consent.Body.String(), "not transmitted") {
		t.Fatalf("partner referral consent disclosure missing: %d %s", consent.Code, consent.Body.String())
	}
	partnerSeedTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: verifierUser, TenantID: a.tenant, ExternalSubject: verifierSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	var partnerID string
	err = partnerSeedTx.QueryRow(ctx, `INSERT INTO partners.organizations(tenant_id,name,service_types)
 VALUES($1::uuid,'Verified Housing Partner',ARRAY['housing','social']) RETURNING id::text`, a.tenant).Scan(&partnerID)
	if err != nil {
		_ = partnerSeedTx.Rollback(ctx)
		t.Fatal(err)
	}
	if _, err := partnerSeedTx.Exec(ctx, `UPDATE partners.organizations SET verified_at=now() WHERE id=$1::uuid`, partnerID); err != nil {
		_ = partnerSeedTx.Rollback(ctx)
		t.Fatal(err)
	}
	var unverifiedPartnerID string
	if err := partnerSeedTx.QueryRow(ctx, `INSERT INTO partners.organizations(tenant_id,name,service_types)
 VALUES($1::uuid,'Unverified Partner',ARRAY['housing']) RETURNING id::text`, a.tenant).Scan(&unverifiedPartnerID); err != nil {
		_ = partnerSeedTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := partnerSeedTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	deniedRegistryTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: a.user, TenantID: a.tenant, ExternalSubject: a.subject, Purpose: "social_support", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedRegistryTx.Exec(ctx, `INSERT INTO partners.organizations(tenant_id,name,service_types) VALUES($1::uuid,'Untrusted Partner',ARRAY['housing'])`, a.tenant); err == nil {
		_ = deniedRegistryTx.Rollback(ctx)
		t.Fatal("veteran must not create partner registry entries")
	}
	_ = deniedRegistryTx.Rollback(ctx)
	deniedTenantChangeTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: verifierUser, TenantID: a.tenant, ExternalSubject: verifierSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := deniedTenantChangeTx.Exec(ctx, `UPDATE partners.organizations SET tenant_id=$2::uuid WHERE id=$1::uuid`, partnerID, b.tenant); err == nil {
		_ = deniedTenantChangeTx.Rollback(ctx)
		t.Fatal("partner verifier must not change immutable tenant ownership")
	}
	_ = deniedTenantChangeTx.Rollback(ctx)
	unverifiedReferral := call(http.MethodPost, "/v1/partners/referrals", "fixture-a", `{"organization_id":"`+unverifiedPartnerID+`","service_type":"housing","consent_version":"1.0","accepted":true}`)
	if unverifiedReferral.Code != http.StatusNotFound {
		t.Fatalf("unverified partner must not receive referrals: %d %s", unverifiedReferral.Code, unverifiedReferral.Body.String())
	}
	directory := call(http.MethodGet, "/v1/partners/organizations?service_type=housing", "fixture-a", "")
	if directory.Code != http.StatusOK || !strings.Contains(directory.Body.String(), "Verified Housing Partner") || strings.Contains(directory.Body.String(), "Unverified Partner") {
		t.Fatalf("verified partner directory filter failed: %d %s", directory.Code, directory.Body.String())
	}
	for _, q := range []struct {
		term  string
		found bool
	}{{"housing", true}, {"%", false}, {"missing", false}} {
		response := call("POST", "/v1/ai/navigation", "fixture-a", `{"service_type":"housing","name":"`+q.term+`"}`)
		if response.Code != 200 || strings.Contains(response.Body.String(), "Verified Housing Partner") != q.found || strings.Contains(response.Body.String(), "Unverified Partner") {
			t.Fatal("directory mismatch", response.Body.String())
		}
	}
	medicalReferral := call(http.MethodPost, "/v1/partners/referrals", "fixture-a", `{"organization_id":"`+partnerID+`","service_type":"medical","consent_version":"1.0","accepted":true}`)
	if medicalReferral.Code != http.StatusBadRequest {
		t.Fatalf("clinical partner referral category must be blocked: %d %s", medicalReferral.Code, medicalReferral.Body.String())
	}
	noConsent := call(http.MethodPost, "/v1/partners/referrals", "fixture-a", `{"organization_id":"`+partnerID+`","service_type":"housing","consent_version":"1.0","accepted":false}`)
	if noConsent.Code != http.StatusBadRequest {
		t.Fatalf("referral without affirmative consent should fail: %d %s", noConsent.Code, noConsent.Body.String())
	}
	referralCreated := call(http.MethodPost, "/v1/partners/referrals", "fixture-a", `{"organization_id":"`+partnerID+`","service_type":"housing","consent_version":"1.0","accepted":true}`)
	if referralCreated.Code != http.StatusCreated {
		t.Fatalf("partner referral create failed: %d %s", referralCreated.Code, referralCreated.Body.String())
	}
	if !strings.Contains(referralCreated.Body.String(), `"external_delivery":false`) {
		t.Fatalf("referral must not be sent to external partner: %s", referralCreated.Body.String())
	}
	var referralEnvelope struct {
		Referral partnerReferral `json:"referral"`
	}
	if err := json.Unmarshal(referralCreated.Body.Bytes(), &referralEnvelope); err != nil {
		t.Fatal(err)
	}
	referral := referralEnvelope.Referral
	if referral.ID == "" || referral.Status != "submitted" || referral.OrganizationName != "Verified Housing Partner" || referral.ConsentVersion != "1.0" {
		t.Fatalf("unexpected partner referral: %+v", referral)
	}
	referralList := call(http.MethodGet, "/v1/partners/referrals", "fixture-a", "")
	if referralList.Code != http.StatusOK || !strings.Contains(referralList.Body.String(), referral.ID) {
		t.Fatalf("veteran referral list failed: %d %s", referralList.Code, referralList.Body.String())
	}
	outsiderReferral := call(http.MethodPost, "/v1/partners/referrals", "fixture-b", `{"organization_id":"`+partnerID+`","service_type":"housing","consent_version":"1.0","accepted":true}`)
	if outsiderReferral.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant partner reference must be hidden: %d %s", outsiderReferral.Code, outsiderReferral.Body.String())
	}
	delistTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: verifierUser, TenantID: a.tenant, ExternalSubject: verifierSubject, Purpose: "administration", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	// Retire both synthetic organizations before the public directory sample.
	if tag, err := delistTx.Exec(ctx, `UPDATE partners.organizations SET verified_at=NULL WHERE id IN ($1::uuid,$2::uuid)`, partnerID, organizationID); err != nil || tag.RowsAffected() != 2 {
		_ = delistTx.Rollback(ctx)
		t.Fatalf("delist synthetic partners: %v, updated %d", err, tag.RowsAffected())
	}
	if err := delistTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	referralWithdrawn := call(http.MethodPatch, "/v1/partners/referrals/"+referral.ID, "fixture-a", `{"status":"withdrawn"}`)
	if referralWithdrawn.Code != http.StatusOK || !strings.Contains(referralWithdrawn.Body.String(), "Verified Housing Partner") {
		t.Fatalf("partner referral withdrawal failed: %d %s", referralWithdrawn.Code, referralWithdrawn.Body.String())
	}
	referralWithdrawnAgain := call(http.MethodPatch, "/v1/partners/referrals/"+referral.ID, "fixture-a", `{"status":"withdrawn"}`)
	if referralWithdrawnAgain.Code != http.StatusConflict {
		t.Fatalf("repeated partner referral withdrawal should fail: %d %s", referralWithdrawnAgain.Code, referralWithdrawnAgain.Body.String())
	}

	t.Run("PublicUkrainianDirectory", func(t *testing.T) {
		checkPublicDirectory(t, ctx, runtime, authz.VerifiedContext{
			SubjectID: verifierUser, TenantID: a.tenant, ExternalSubject: verifierSubject,
			Purpose: "administration", RequestID: uuid.NewString(),
		}, call)
	})
}
