// Package deadlines emits in-app case alerts. It sends no case information to third parties.
package deadlines

import (
	"context"
	"fmt"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Sweep records the current level once per case and deadline. Concurrent retries
// converge on the partial unique index. Alert windows are pilot defaults.
func Sweep(ctx context.Context, pool *pgxpool.Pool, v authz.VerifiedContext) (int64, error) {
	if v.Purpose != "case_management" || v.Action != "check_deadlines" {
		return 0, authz.ErrInvalidVerifiedContext
	}
	tx, err := authz.BeginScopedTx(ctx, pool, v)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.Background())
	var allowed bool
	if err = tx.QueryRow(ctx, `SELECT authz.deadline_worker()`).Scan(&allowed); err != nil {
		return 0, err
	}
	if !allowed {
		return 0, fmt.Errorf("inactive or unauthorized deadline worker")
	}
	tag, err := tx.Exec(ctx, `WITH pending AS (
   SELECT id,tenant_id,status,least(due_at,follow_up_at) deadline
   FROM public.support_cases
   WHERE tenant_id=authz.current_tenant_id() AND status NOT IN ('closed','resolved')
    AND least(due_at,follow_up_at)<=now()+interval '4 hours'
 )
 INSERT INTO public.case_events(case_id,tenant_id,status,reason,deadline,actor_id,request_id)
 SELECT id,tenant_id,status,
 CASE WHEN deadline<=now()-interval '72 hours' THEN 'E3'
      WHEN deadline<=now()-interval '24 hours' THEN 'E2'
      WHEN deadline<=now() THEN 'E1' ELSE 'E0' END,
 deadline,authz.current_user_id(),authz.current_request_id()
 FROM pending ON CONFLICT DO NOTHING`)
	if err != nil {
		return 0, err
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	return tag.RowsAffected(), nil
}
