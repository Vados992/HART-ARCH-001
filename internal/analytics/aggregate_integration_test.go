package analytics

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/store"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestAggregateSupportCasesEnforcesServiceRoleAndDistinctCohort(t *testing.T) {
	migrationDSN := os.Getenv("HART_TEST_DATABASE_URL")
	runtimeDSN := os.Getenv("HART_RUNTIME_DATABASE_URL")
	analyticsDSN := os.Getenv("HART_ANALYTICS_DATABASE_URL")
	if migrationDSN == "" || runtimeDSN == "" || analyticsDSN == "" {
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
	analyticsPool, err := pgxpool.New(ctx, analyticsDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer analyticsPool.Close()

	tenant, service := uuid.NewString(), uuid.NewString()
	serviceSubject := "analytics-service-" + uuid.NewString()
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, serviceSubject, service, tenant); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.roles(code,description) VALUES('analytics_service','Analytics aggregation workload') ON CONFLICT(code) DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1::uuid,id,$2::uuid FROM authz.roles WHERE code='analytics_service'`, service, tenant); err != nil {
		t.Fatal(err)
	}

	veteranSubjects := make([]string, 5)
	for i := range veteranSubjects {
		user := uuid.NewString()
		veteranSubjects[i] = "analytics-veteran-" + uuid.NewString()
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.identities(subject,user_id,tenant_id) VALUES($1,$2::uuid,$3::uuid)`, veteranSubjects[i], user, tenant); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Exec(ctx, `INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT(subject) DO NOTHING`, veteranSubjects[i]); err != nil {
			t.Fatal(err)
		}
		if _, err := migrator.Exec(ctx, `INSERT INTO authz.user_roles(user_id,role_id,tenant_id) SELECT $1,id,$2 FROM authz.roles WHERE code='veteran'`, user, tenant); err != nil {
			t.Fatal(err)
		}
		ownerTx, err := authz.BeginScopedTx(ctx, runtime, authz.VerifiedContext{SubjectID: user, TenantID: tenant, ExternalSubject: veteranSubjects[i], Purpose: "case_management", RequestID: uuid.NewString()})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := ownerTx.Exec(ctx, `INSERT INTO support_cases(id,title,description,category,created_by,tenant_id) VALUES($1::uuid,$2,'','social',$3,$4::uuid)`, uuid.NewString(), "Social request "+uuid.NewString(), veteranSubjects[i], tenant); err != nil {
			_ = ownerTx.Rollback(ctx)
			t.Fatal(err)
		}
		if i < 4 {
			if _, err := ownerTx.Exec(ctx, `INSERT INTO support_cases(id,title,description,category,created_by,tenant_id) VALUES($1::uuid,$2,'','legal',$3,$4::uuid)`, uuid.NewString(), "Legal request "+uuid.NewString(), veteranSubjects[i], tenant); err != nil {
				_ = ownerTx.Rollback(ctx)
				t.Fatal(err)
			}
		}
		if err := ownerTx.Commit(ctx); err != nil {
			t.Fatal(err)
		}
	}

	verified := authz.VerifiedContext{SubjectID: service, TenantID: tenant, ExternalSubject: serviceSubject, Purpose: "administration", Action: "aggregate_support_cases", RequestID: uuid.NewString()}
	n, err := AggregateSupportCases(ctx, analyticsPool, verified)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("expected one distinct-person cohort-qualified metric, got %d", n)
	}
	if _, err := AggregateSupportCases(ctx, analyticsPool, verified); err != nil {
		t.Fatal(err)
	}
	readTx, err := authz.BeginScopedTx(ctx, runtime, verified)
	if err != nil {
		t.Fatal(err)
	}
	var count, cohort int
	if err := readTx.QueryRow(ctx, `SELECT metric_value,cohort_size FROM analytics.tenant_aggregate_metrics WHERE tenant_id=$1::uuid AND metric_code='support_case_count' AND dimension->>'category'='social'`, tenant).Scan(&count, &cohort); err != nil {
		t.Fatal(err)
	}
	if count != 5 || cohort != 5 {
		t.Fatalf("expected five cases from five veterans, got count=%d cohort=%d", count, cohort)
	}
	var hours int
	if err := readTx.QueryRow(ctx, "SELECT count(*) FROM analytics.tenant_aggregate_metrics WHERE metric_code='open_case_mean_hours' AND cohort_size>=5").Scan(&hours); err != nil || hours != 1 {
		t.Fatal("expected one safe age metric", hours, err)
	}
	var suppressed int
	if err := readTx.QueryRow(ctx, `SELECT count(*) FROM analytics.tenant_aggregate_metrics WHERE tenant_id=$1::uuid AND dimension->>'category'='legal'`, tenant).Scan(&suppressed); err != nil {
		t.Fatal(err)
	}
	if suppressed != 0 {
		t.Fatalf("four-person cohort should be suppressed, found %d metrics", suppressed)
	}
	if err := readTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	denied := authz.VerifiedContext{SubjectID: uuid.NewString(), TenantID: tenant, ExternalSubject: "ordinary-user-" + uuid.NewString(), Purpose: "administration", Action: "aggregate_support_cases", RequestID: uuid.NewString()}
	if _, err := AggregateSupportCases(ctx, analyticsPool, denied); err == nil {
		t.Fatal("unprovisioned identity must not invoke aggregation")
	}
}
