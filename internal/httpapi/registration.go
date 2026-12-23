package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type enrollment struct {
	ID        string     `json:"id,omitempty"`
	Attempt   int        `json:"attempt"`
	Status    string     `json:"status"`
	Submitted time.Time  `json:"submitted_at"`
	Reason    string     `json:"reason,omitempty"`
	Challenge string     `json:"challenge,omitempty"`
	Reviewed  *time.Time `json:"reviewed_at,omitempty"`
}

func registrationInput(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		writeError(w, 400, "invalid_registration_input")
		return false
	}
	return true
}

func (s *Server) registration(w http.ResponseWriter, r *http.Request) {
	p, tx, ctx := getP(r), getTx(r), r.Context()
	var item enrollment
	load := func() error {
		return tx.QueryRow(ctx, `SELECT id::text,attempt,status,submitted_at,reason,coalesce(authz.my_challenge(id),''),reviewed_at
 FROM authz.registrations WHERE tenant_id=$1 AND subject=$2 ORDER BY attempt DESC LIMIT 1`, p.TenantID, p.Subject).
			Scan(&item.ID, &item.Attempt, &item.Status, &item.Submitted, &item.Reason, &item.Challenge, &item.Reviewed)
	}
	if err := load(); errors.Is(err, pgx.ErrNoRows) {
		item.Status = "none"
	} else if err != nil {
		writeError(w, 500, "registration_read_failed")
		return
	}
	action := "read"
	if r.Method == "POST" {
		var in struct {
			Previous *int `json:"previous_attempt"`
		}
		if !registrationInput(w, r, &in) {
			return
		}
		if in.Previous == nil || *in.Previous < 0 {
			writeError(w, 400, "previous_attempt_required")
			return
		}
		// A transport retry of the same request returns the outstanding application.
		if item.Status == "pending" && *in.Previous == item.Attempt-1 {
			action = "retry"
		} else {
			if *in.Previous != item.Attempt || (item.Status != "none" && item.Status != "declined") {
				writeError(w, 409, "registration_changed")
				return
			}
			tag, err := tx.Exec(ctx, `INSERT INTO authz.registrations(attempt) VALUES($1) ON CONFLICT DO NOTHING`, item.Attempt+1)
			if err != nil || load() != nil {
				writeError(w, 500, "registration_submit_failed")
				return
			}
			if tag.RowsAffected() == 0 {
				action = "retry"
			} else if item.Attempt == 1 {
				action = "submit"
			} else {
				action = "appeal"
			}
		}
	}
	if s.audit(ctx, tx, p, action, "registration", item.ID, p.RequestID) != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, item)
}

func (s *Server) reviewAllowed(w http.ResponseWriter, p requestPrincipal, action string) bool {
	if !s.authorize(p, action, authz.Resource{Type: "registration", TenantID: p.TenantID, Sensitivity: "standard"}, "administration", p.MFA) {
		writeError(w, 403, "registration_operator_mfa_required")
		return false
	}
	if s.registrationTenant == "" || p.TenantID != s.registrationTenant {
		writeError(w, 403, "registration_out_of_scope")
		return false
	}
	return true
}

func (s *Server) registrationQueue(w http.ResponseWriter, r *http.Request) {
	p, tx, ctx := getP(r), getTx(r), r.Context()
	if !s.reviewAllowed(w, p, "read") {
		return
	}
	status := r.URL.Query().Get("status")
	if status == "" {
		status = "pending"
	}
	if status != "pending" && status != "declined" && status != "approved" {
		writeError(w, 400, "unknown_status")
		return
	}
	var after *uuid.UUID
	if x := r.URL.Query().Get("after"); x != "" {
		v, e := uuid.Parse(x)
		if e != nil {
			writeError(w, 400, "invalid_cursor")
			return
		}
		after = &v
	}
	var pending, approved, declined, overdue, exhausted int
	err := tx.QueryRow(ctx, `SELECT count(*) FILTER(WHERE status='pending'),count(*) FILTER(WHERE status='approved'),
 count(*) FILTER(WHERE status='declined'),count(*) FILTER(WHERE status='pending' AND submitted_at<=now()-interval '24 hours'),
 (SELECT count(*) FROM authz.operator_alerts WHERE tenant_id=$1 AND attempts=6 AND delivered_at IS NULL AND available_at<=now())
 FROM authz.registrations WHERE tenant_id=$1`, p.TenantID).Scan(&pending, &approved, &declined, &overdue, &exhausted)
	if err != nil {
		writeError(w, 500, "registration_summary_failed")
		return
	}
	rows, err := tx.Query(ctx, `SELECT id::text,attempt,status,submitted_at,reason,reviewed_at
 FROM authz.registrations WHERE tenant_id=$1 AND status=$2
 AND ($3::uuid IS NULL OR (submitted_at,id)>(SELECT submitted_at,id FROM authz.registrations WHERE id=$3 AND tenant_id=$1))
 ORDER BY submitted_at,id LIMIT 26`, p.TenantID, status, after)
	if err != nil {
		writeError(w, 500, "queue_read_failed")
		return
	}
	defer rows.Close()
	items := []enrollment{}
	for rows.Next() {
		var v enrollment
		if rows.Scan(&v.ID, &v.Attempt, &v.Status, &v.Submitted, &v.Reason, &v.Reviewed) != nil {
			writeError(w, 500, "queue_read_failed")
			return
		}
		items = append(items, v)
	}
	if rows.Err() != nil || s.audit(ctx, tx, p, "list", "registration", "", p.RequestID) != nil {
		writeError(w, 500, "queue_read_failed")
		return
	}
	var next string
	if len(items) > 25 {
		items = items[:25]
		next = items[24].ID
	}
	writeJSON(w, 200, map[string]any{"items": items, "next": next, "counts": map[string]int{"pending": pending, "approved": approved, "declined": declined, "overdue": overdue, "exhausted": exhausted}})
}

func (s *Server) reviewRegistration(w http.ResponseWriter, r *http.Request) {
	p, tx, ctx := getP(r), getTx(r), r.Context()
	if !s.reviewAllowed(w, p, "decide") {
		return
	}
	id, err := uuid.Parse(r.PathValue("id"))
	if err != nil {
		writeError(w, 400, "invalid_id")
		return
	}
	var in struct {
		Status    string `json:"status"`
		Reason    string `json:"reason"`
		Challenge string `json:"challenge"`
		Manual    bool   `json:"manual_check"`
	}
	if !registrationInput(w, r, &in) {
		return
	}
	proof := strings.ToLower(strings.TrimSpace(in.Challenge))
	valid := in.Status == "approved" && in.Reason == "" && len(proof) == 12 ||
		in.Status == "declined" && proof == "" && (in.Reason == "incomplete" || in.Reason == "mismatch" || in.Reason == "eligibility_unconfirmed")
	if !valid || !in.Manual {
		writeError(w, 422, "manual_check_or_reason_required")
		return
	}
	var ok bool
	err = tx.QueryRow(ctx, `SELECT authz.decide_registration($1,$2,$3,$4)`, id, in.Status, in.Reason, proof).Scan(&ok)
	var dbErr *pgconn.PgError
	if errors.As(err, &dbErr) && dbErr.Code == "23505" {
		writeError(w, 409, "registration_changed")
		return
	}
	if err != nil {
		writeError(w, 500, "registration_review_failed")
		return
	}
	if !ok {
		writeError(w, 404, "registration_or_challenge_unavailable")
		return
	}
	if s.audit(ctx, tx, p, in.Status, "registration", id.String(), p.RequestID) != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]string{"status": in.Status})
}
