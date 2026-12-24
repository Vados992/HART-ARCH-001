package authz

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// VerifiedContext must be constructed only from a successfully validated identity-provider
// response and server-side authorization lookups. Never populate it from request headers/body.
type VerifiedContext struct {
	SubjectID           string
	TenantID            string
	ExternalSubject     string
	Purpose             string
	Action              string
	RequestID           string
	StepUpAuthenticated bool
}

var ErrInvalidVerifiedContext = errors.New("invalid verified authorization context")

func (v VerifiedContext) Validate() error {
	if _, err := uuid.Parse(v.SubjectID); err != nil {
		return ErrInvalidVerifiedContext
	}
	if _, err := uuid.Parse(v.TenantID); err != nil {
		return ErrInvalidVerifiedContext
	}
	if strings.TrimSpace(v.ExternalSubject) == "" || len(v.ExternalSubject) > 512 {
		return ErrInvalidVerifiedContext
	}
	if strings.TrimSpace(v.RequestID) == "" || len(v.RequestID) > 128 {
		return ErrInvalidVerifiedContext
	}
	switch v.Purpose {
	case "self_access", "care_delivery", "psychological_support", "case_management", "social_support", "legal_assistance", "employment_support", "administration":
	default:
		return ErrInvalidVerifiedContext
	}
	action := v.Action
	if action == "" {
		action = "request"
	}
	switch action {
	case "care_visit", "device_binding", "registration_self", "registration_review", "request", "assign_legal_matter", "assign_case", "update_case_status", "aggregate_support_cases", "check_deadlines":
		return nil
	default:
		return ErrInvalidVerifiedContext
	}
}

// BeginScopedTx starts a transaction and installs request-scoped PostgreSQL settings
// using set_config(..., true), so settings are cleared automatically at transaction end.
// Callers must use the returned tx for every protected query and must commit/rollback it.
func BeginScopedTx(ctx context.Context, pool *pgxpool.Pool, v VerifiedContext) (pgx.Tx, error) {
	if pool == nil || v.Validate() != nil {
		return nil, ErrInvalidVerifiedContext
	}
	action := v.Action
	if action == "" {
		action = "request"
	}
	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return nil, err
	}
	_, err = tx.Exec(ctx, `SELECT
		set_config('app.user_id', $1, true),
		set_config('app.tenant_id', $2, true),
		set_config('app.purpose', $3, true),
		set_config('app.request_id', $4, true),
		set_config('app.step_up', $5, true),
		set_config('app.subject', $6, true),
		set_config('app.action', $7, true)`,
		v.SubjectID, v.TenantID, v.Purpose, v.RequestID, strconv.FormatBool(v.StepUpAuthenticated), v.ExternalSubject, action)
	if err != nil {
		_ = tx.Rollback(ctx)
		return nil, err
	}
	return tx, nil
}
