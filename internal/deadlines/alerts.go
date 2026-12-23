package deadlines

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// DispatchOne leases a single reminder. The receiver deduplicates by event UUID.
// Never hold a row lock while waiting for a network request.
func DispatchOne(ctx context.Context, pool *pgxpool.Pool, v authz.VerifiedContext, gateway *connectors.Gateway) (bool, error) {
	if gateway == nil || v.Action != "check_deadlines" || v.Purpose != "case_management" {
		return false, authz.ErrInvalidVerifiedContext
	}
	tx, err := authz.BeginScopedTx(ctx, pool, v)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(context.Background())
	var event string
	var attempt int
	err = tx.QueryRow(ctx, `WITH due AS (
 SELECT event_id FROM authz.operator_alerts
 WHERE tenant_id=authz.current_tenant_id() AND authz.deadline_worker()
 AND available_at<=now() AND delivered_at IS NULL AND attempts<6
 ORDER BY available_at,event_id LIMIT 1 FOR UPDATE SKIP LOCKED)
 UPDATE authz.operator_alerts a SET attempts=attempts+1,
 available_at=now()+interval '5 minutes'*(1<<attempts)
 FROM due WHERE a.event_id=due.event_id RETURNING a.event_id::text,a.attempts`).Scan(&event, &attempt)
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err = tx.Commit(ctx); err != nil {
		return false, err
	}
	network, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	_, err = gateway.Do(network, http.MethodPost, "/v1/operator-alerts", uuid.NewString(), event,
		[]byte(`{"type":"registration_review_due","version":1}`))
	if err != nil {
		return false, errors.New("operator reminder was not acknowledged")
	}
	ack, err := authz.BeginScopedTx(ctx, pool, v)
	if err != nil {
		return false, err
	}
	defer ack.Rollback(context.Background())
	// A concurrent decision can already have removed the reminder.
	_, err = ack.Exec(ctx, `UPDATE authz.operator_alerts SET delivered_at=now()
 WHERE event_id=$1 AND attempts=$2 AND delivered_at IS NULL AND tenant_id=authz.current_tenant_id() AND authz.deadline_worker()`, event, attempt)
	if err != nil {
		return false, err
	}
	return true, ack.Commit(ctx)
}
