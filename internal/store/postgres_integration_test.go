package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPostgresMigrationsAndTransactionLocalContext(t *testing.T) {
	dsn := os.Getenv("HART_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("HART_TEST_DATABASE_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := pool.Ping(ctx); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("first migration pass: %v", err)
	}
	if err := Migrate(ctx, pool); err != nil {
		t.Fatalf("second migration pass must be idempotent: %v", err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM public.hart_schema_migrations`).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count < 4 {
		t.Fatalf("expected at least four recorded migrations, got %d", count)
	}

	conn, err := pool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Release()
	tx, err := conn.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = tx.Exec(ctx, `SELECT set_config('app.user_id',$1,true),set_config('app.tenant_id',$2,true),set_config('app.purpose',$3,true),set_config('app.action',$4,true)`,
		"00000000-0000-4000-8000-000000000001", "00000000-0000-4000-8000-000000000002", "self_access", "assign_legal_matter"); err != nil {
		t.Fatal(err)
	}
	var user, tenant, purpose, action string
	if err = tx.QueryRow(ctx, `SELECT current_setting('app.user_id'),current_setting('app.tenant_id'),current_setting('app.purpose'),authz.current_action()`).Scan(&user, &tenant, &purpose, &action); err != nil {
		t.Fatal(err)
	}
	if user != "00000000-0000-4000-8000-000000000001" || tenant != "00000000-0000-4000-8000-000000000002" || purpose != "self_access" || action != "assign_legal_matter" {
		t.Fatalf("unexpected scoped settings: %q %q %q %q", user, tenant, purpose, action)
	}
	if err = tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	var reset, resetAction string
	if err = conn.QueryRow(ctx, `SELECT coalesce(current_setting('app.user_id',true),''),coalesce(current_setting('app.action',true),'')`).Scan(&reset, &resetAction); err != nil {
		t.Fatal(err)
	}
	if reset != "" || resetAction != "" {
		t.Fatalf("transaction-local context leaked across pooled connection: user=%q action=%q", reset, resetAction)
	}
}

func TestPostgresRLSRejectsCrossTenantAndUnassignedAccess(t *testing.T) {
	dsn := os.Getenv("HART_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("HART_TEST_DATABASE_URL is not configured")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := Migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	runtimeDSN := os.Getenv("HART_RUNTIME_DATABASE_URL")
	if runtimeDSN == "" {
		t.Skip("HART_RUNTIME_DATABASE_URL is not configured")
	}
	runtimePool, err := pgxpool.New(ctx, runtimeDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer runtimePool.Close()
	if err := runtimePool.Ping(ctx); err != nil {
		t.Fatal(err)
	}

	tenantA, tenantB := uuid.NewString(), uuid.NewString()
	userA, userB, staff := uuid.NewString(), uuid.NewString(), uuid.NewString()
	subjectA, subjectB, subjectStaff := "it-veteran-"+uuid.NewString(), "it-other-"+uuid.NewString(), "it-staff-"+uuid.NewString()
	caseA, caseB := uuid.NewString(), uuid.NewString()
	for _, u := range []struct{ id, tenant, subject string }{{userA, tenantA, subjectA}, {userB, tenantB, subjectB}, {staff, tenantA, subjectStaff}} {
		if _, err := pool.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, u.subject, u.id, u.tenant); err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT(subject) DO NOTHING`, u.subject); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `INSERT INTO authz.roles(code,description) VALUES('coordinator','Integration test coordinator') ON CONFLICT(code) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='coordinator'`, staff, tenantA); err != nil {
		t.Fatal(err)
	}
	for _, v := range []struct{ id, tenant string }{{userA, tenantA}, {userB, tenantB}} {
		if _, err := pool.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1,id,$2 FROM authz.roles WHERE code='veteran'`, v.id, v.tenant); err != nil {
			t.Fatal(err)
		}
	}
	profileTx, err := authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: userA, TenantID: tenantA, ExternalSubject: subjectA, Purpose: "self_access", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := profileTx.Exec(ctx, `INSERT INTO veteran.profiles(user_id,tenant_id,display_name) VALUES($1::uuid,$2::uuid,'Veteran A')`, userA, tenantA); err != nil {
		_ = profileTx.Rollback(ctx)
		t.Fatal(err)
	}
	if err := profileTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	auditTx, err := authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: userA, TenantID: tenantA, ExternalSubject: subjectA, Purpose: "self_access", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auditTx.Exec(ctx, `INSERT INTO public.audit_events(actor_subject,action,resource_type,resource_id,request_id,tenant_id) VALUES($1,'read','profile','profile-a',$2,$3::uuid)`, subjectA, uuid.NewString(), tenantA); err != nil {
		_ = auditTx.Rollback(ctx)
		t.Fatalf("tenant audit insert rejected: %v", err)
	}
	if err := auditTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	crossAuditTx, err := authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: userA, TenantID: tenantA, ExternalSubject: subjectA, Purpose: "self_access", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	_, err = crossAuditTx.Exec(ctx, `INSERT INTO public.audit_events(actor_subject,action,resource_type,resource_id,request_id,tenant_id) VALUES($1,'read','profile','profile-b',$2,$3::uuid)`, subjectA, uuid.NewString(), tenantB)
	if err == nil {
		_ = crossAuditTx.Rollback(ctx)
		t.Fatal("cross-tenant audit insert unexpectedly succeeded")
	}
	_ = crossAuditTx.Rollback(ctx)
	for _, v := range []struct{ id, title, subject, user, tenant string }{{caseA, "Tenant A case", subjectA, userA, tenantA}, {caseB, "Tenant B case", subjectB, userB, tenantB}} {
		seedTx, err := authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: v.user, TenantID: v.tenant, ExternalSubject: v.subject, Purpose: "case_management", RequestID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := seedTx.Exec(ctx, `INSERT INTO support_cases(id,title,description,category,created_by,tenant_id) VALUES($1::uuid,$2,'','social',$3,$4::uuid)`, v.id, v.title, v.subject, v.tenant); err != nil {
			_ = seedTx.Rollback(ctx)
			t.Fatal(err)
		}
		if err := seedTx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	// The veteran can see only their own tenant's case.
	tx, err := authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: userA, TenantID: tenantA, ExternalSubject: subjectA, Purpose: "case_management", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	var visible int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM support_cases`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 1 {
		t.Fatalf("cross-tenant row visible: expected 1, got %d", visible)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM veteran.profiles`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 1 {
		t.Fatalf("owner should see exactly one profile, got %d", visible)
	}
	otherTx, err := authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: userB, TenantID: tenantB, ExternalSubject: subjectB, Purpose: "self_access", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if err := otherTx.QueryRow(ctx, `SELECT count(*) FROM veteran.profiles`).Scan(&visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatalf("cross-tenant profile became visible: %d", visible)
	}
	if err := otherTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	// RLS WITH CHECK must reject an attempt to write into another tenant.
	_, err = tx.Exec(ctx, `INSERT INTO support_cases(id,title,description,category,created_by,tenant_id) VALUES($1::uuid,'Spoofed tenant','','social',$2,$3::uuid)`, uuid.NewString(), subjectA, tenantB)
	if err == nil {
		t.Fatal("cross-tenant INSERT unexpectedly succeeded")
	}
	_ = tx.Rollback(ctx)

	// A coordinator queue may see unassigned cases inside its tenant, but never cross-tenant rows.
	tx, err = authz.BeginScopedTx(ctx, runtimePool, authz.VerifiedContext{SubjectID: staff, TenantID: tenantA, ExternalSubject: subjectStaff, Purpose: "case_management", RequestID: uuid.NewString()})
	if err != nil {
		t.Fatal(err)
	}
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM support_cases`).Scan(&visible); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if visible != 1 {
		_ = tx.Rollback(ctx)
		t.Fatalf("coordinator should see exactly its tenant queue, got %d cases", visible)
	}
	var crossTenantVisible int
	if err := tx.QueryRow(ctx, `SELECT count(*) FROM support_cases WHERE id=$1::uuid`, caseB).Scan(&crossTenantVisible); err != nil {
		_ = tx.Rollback(ctx)
		t.Fatal(err)
	}
	if crossTenantVisible != 0 {
		_ = tx.Rollback(ctx)
		t.Fatalf("coordinator saw %d cross-tenant cases", crossTenantVisible)
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	// Reusing the same physical connection must not retain transaction-local identity.
	conn, err := runtimePool.Acquire(ctx)
	if err != nil {
		t.Fatal(err)
	}
	tx2, err := conn.Begin(ctx)
	if err != nil {
		conn.Release()
		t.Fatal(err)
	}
	if _, err := tx2.Exec(ctx, `SELECT set_config('app.user_id',$1,true),set_config('app.tenant_id',$2,true),set_config('app.subject',$3,true)`, userA, tenantA, subjectA); err != nil {
		_ = tx2.Rollback(ctx)
		conn.Release()
		t.Fatal(err)
	}
	if err := tx2.Commit(ctx); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	if err := conn.QueryRow(ctx, `SELECT count(*) FROM support_cases`).Scan(&visible); err != nil {
		conn.Release()
		t.Fatal(err)
	}
	conn.Release()
	if visible != 0 {
		t.Fatalf("pooled connection retained RLS identity; visible rows=%d", visible)
	}
}
