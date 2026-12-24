package store

import (
	"context"
	"os"
	"strings"

	"github.com/Vados992/HART-ARCH-001/internal/config"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Workloads do not use interactive OIDC. Require the exact workload login
// and consult the same independent release log as the API before each run.
func WorkloadConfig(dsn string) (string, bool) {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("APP_ENV"))) {
	case "test", "development":
		return "", true
	case "staging", "production":
		id := os.Getenv("HART_RELEASE_ID")
		return id, config.ValidRelease(id) && config.VerifiedDB(dsn) && os.Getenv("MIGRATIONS_DATABASE_URL") == ""
	default:
		return "", false
	}
}
func WorkloadAllowed(ctx context.Context, db *pgxpool.Pool, login, tenant, release string) bool {
	var ok bool
	err := db.QueryRow(ctx, `SELECT current_user=$1::name AND current_user=session_user AND
 NOT (rolsuper OR rolbypassrls OR rolcreaterole OR rolcreatedb OR rolreplication)
 AND NOT EXISTS(SELECT FROM pg_auth_members WHERE member=current_user::regrole)
 AND authz.live_allowed($2,$3)
 FROM pg_roles WHERE rolname=current_user`, login, tenant, release).Scan(&ok)
	if err != nil || !ok {
		return false
	}
	if login == "hart_runtime" {
		return db.QueryRow(ctx, "SELECT authz.runtime_safe()").Scan(&ok) == nil && ok
	}
	return login == "hart_analytics"
}
