package store

import (
	"context"
	"os"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestReleaseIsolationAndQuota(t *testing.T) {
	if os.Getenv("HART_TEST_DATABASE_URL") == "" || os.Getenv("HART_RUNTIME_DATABASE_URL") == "" {
		t.Skip("requires disposable PostgreSQL")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	owner, e := Open(ctx, os.Getenv("HART_TEST_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer owner.Close()
	if e = Migrate(ctx, owner); e != nil {
		t.Fatal(e)
	}
	pool, e := Open(ctx, os.Getenv("HART_RUNTIME_DATABASE_URL"))
	if e != nil {
		t.Fatal(e)
	}
	defer pool.Close()
	tenant, release := uuid.NewString(), uuid.NewString()
	if WorkloadAllowed(ctx, pool, "hart_runtime", tenant, release) {
		t.Fatal("unreviewed deployment")
	}
	if !WorkloadAllowed(ctx, pool, "hart_runtime", tenant, "") {
		t.Fatal("synthetic run denied")
	}
	for _, q := range []string{"SELECT * FROM authz.short_proofs", "SELECT * FROM authz.request_budget", "DELETE FROM authz.release_log", "INSERT INTO authz.owner_signoff DEFAULT VALUES", "INSERT INTO authz.security_signoff DEFAULT VALUES"} {
		if _, e = pool.Exec(ctx, q); e == nil {
			t.Fatalf("runtime control permission %s", q)
		}
	}
	for i := 1; i <= 12; i++ {
		var ok bool
		if e = pool.QueryRow(ctx, "SELECT authz.reserve_budget($1,'synthetic','review')", tenant).Scan(&ok); e != nil || ok != (i <= 10) {
			t.Fatalf("decision %d %v %v", i, ok, e)
		}
	}
	var revoke bool
	if err := pool.QueryRow(ctx, `SELECT bool_and(authz.reserve_budget($1,'synthetic','general')) FROM generate_series(1,120)`, tenant).Scan(&revoke); err != nil || !revoke {
		t.Fatal("general quota", err)
	}
	if err := pool.QueryRow(ctx, `SELECT NOT authz.reserve_budget($1,'synthetic','general') AND authz.reserve_budget($1,'synthetic','unbind')`, tenant).Scan(&revoke); err != nil || !revoke {
		t.Fatal("device revocation blocked", err)
	}
	// Keep simulated decisions private to this transaction, never enable a live path.
	tx, e := owner.Begin(ctx)
	if e != nil {
		t.Fatal(e)
	}
	defer tx.Rollback(ctx)
	check := func(id, rel string, want bool) {
		t.Helper()
		var ok bool
		if err := tx.QueryRow(ctx, "SELECT authz.live_allowed($1,$2)", id, rel).Scan(&ok); err != nil || ok != want {
			t.Fatalf("release check %v expected %v, %v", ok, want, err)
		}
	}
	run := func(query string) {
		t.Helper()
		if _, err := tx.Exec(ctx, query, tenant, release); err != nil {
			t.Fatal(err)
		}
	}
	run("INSERT INTO authz.owner_signoff(tenant,release_id,decision) VALUES($1,$2,'owner')")
	check(tenant, release, false)
	run("INSERT INTO authz.security_signoff(tenant,release_id,decision) VALUES($1,$2,'security')")
	check(tenant, release, false)
	run("UPDATE authz.release_log SET signer='synthetic_different_reviewer' WHERE tenant=$1 AND release_id=$2 AND decision='security'")
	check(tenant, release, true)
	check(tenant, "", false)
	check(uuid.NewString(), release, false)
	check(tenant, uuid.NewString(), false)
	run("UPDATE authz.release_log SET recorded=now()-interval '31 days' WHERE tenant=$1 AND release_id=$2")
	check(tenant, release, false)
	run("UPDATE authz.release_log SET recorded=now() WHERE tenant=$1 AND release_id=$2")
	check(tenant, release, true)
	run("INSERT INTO authz.incident_stop(tenant,release_id,decision) VALUES($1,$2,'stop')")
	check(tenant, release, false)
}
