package analytics

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

var ErrNotAnalyticsService = errors.New("analytics service role required")

// AggregateSupportCases writes only tenant-scoped counts with a minimum cohort of five.
// It never exports subject identifiers, case text, or individual case rows.
func AggregateSupportCases(ctx context.Context, pool *pgxpool.Pool, verified authz.VerifiedContext) (int, error) {
	if verified.Purpose != "administration" || verified.Action != "aggregate_support_cases" {
		return 0, authz.ErrInvalidVerifiedContext
	}
	if err := verified.Validate(); err != nil {
		return 0, err
	}
	tx, err := authz.BeginScopedTx(ctx, pool, verified)
	if err != nil {
		return 0, err
	}
	committed := false
	defer func() {
		if !committed {
			_ = tx.Rollback(context.Background())
		}
	}()

	var allowed bool
	if err := tx.QueryRow(ctx, `SELECT authz.has_role('analytics_service') AND EXISTS(SELECT FROM authz.identities
 WHERE active AND user_id=authz.current_user_id() AND tenant_id=authz.current_tenant_id() AND subject=authz.current_subject())`).Scan(&allowed); err != nil {
		return 0, err
	}
	if !allowed {
		return 0, ErrNotAnalyticsService
	}

	if _, err = tx.Exec(ctx, "SELECT pg_advisory_xact_lock(hashtextextended(authz.current_tenant_id()::text,1))"); err != nil {
		return 0, err
	}
	day := time.Now().UTC().Format("2006-01-02")
	if _, err := tx.Exec(ctx, `DELETE FROM analytics.tenant_aggregate_metrics WHERE tenant_id=authz.current_tenant_id() AND metric_date=$1::date AND metric_code IN ('support_case_count','open_case_mean_hours')`, day); err != nil {
		return 0, fmt.Errorf("clear previous aggregate: %w", err)
	}
	rows, err := tx.Query(ctx, `SELECT category,status,count(*)::bigint,count(DISTINCT created_by)::integer,
 greatest(0,round(avg(extract(epoch from (now()-created_at)))/3600))::bigint
 FROM support_cases
 GROUP BY category,status
 HAVING count(DISTINCT created_by)>=5
 ORDER BY category,status`)
	if err != nil {
		return 0, err
	}
	type metric struct {
		category, status string
		count, hours     int64
		cohort           int32
	}
	metrics := []metric{}
	for rows.Next() {
		var m metric
		if err := rows.Scan(&m.category, &m.status, &m.count, &m.cohort, &m.hours); err != nil {
			rows.Close()
			return 0, err
		}
		metrics = append(metrics, m)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return 0, err
	}
	for _, m := range metrics {
		if m.status != "closed" && m.status != "resolved" {
			if _, err = tx.Exec(ctx, `INSERT INTO analytics.tenant_aggregate_metrics(tenant_id,metric_date,metric_code,dimension,metric_value,cohort_size)
 VALUES(authz.current_tenant_id(),$1::date,'open_case_mean_hours',jsonb_build_object('category',$2::text,'status',$3::text),$4::bigint,$5::integer)`, day, m.category, m.status, m.hours, m.cohort); err != nil {
				return 0, err
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO analytics.tenant_aggregate_metrics(tenant_id,metric_date,metric_code,dimension,metric_value,cohort_size)
  VALUES(authz.current_tenant_id(),$1::date,'support_case_count',jsonb_build_object('category',$2::text,'status',$3::text),$4::bigint,$5::integer)
  ON CONFLICT(tenant_id,metric_date,metric_code,dimension)
  DO UPDATE SET metric_value=EXCLUDED.metric_value,cohort_size=EXCLUDED.cohort_size,refreshed_at=now()`, day, m.category, m.status, m.count, m.cohort)
		if err != nil {
			return 0, fmt.Errorf("write aggregate metric: %w", err)
		}
	}
	_, err = tx.Exec(ctx, `INSERT INTO audit_events(actor_subject,action,resource_type,resource_id,request_id,tenant_id)
 VALUES($1,'aggregate','analytics','support_case_count',$2,authz.current_tenant_id())`, verified.ExternalSubject, verified.RequestID)
	if err != nil {
		return 0, fmt.Errorf("write analytics audit event: %w", err)
	}
	if err = tx.Commit(ctx); err != nil {
		return 0, err
	}
	committed = true
	return len(metrics), nil
}

func ValidServiceIdentity(subject, userID, tenantID string) bool {
	if subject == "" || len(subject) > 512 {
		return false
	}
	if _, err := uuid.Parse(userID); err != nil {
		return false
	}
	if _, err := uuid.Parse(tenantID); err != nil {
		return false
	}
	return true
}
