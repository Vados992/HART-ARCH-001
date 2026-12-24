package httpapi

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

type careArea struct{ schema, purpose string }
type visit struct {
	ID     string    `json:"id"`
	Format string    `json:"format"`
	Starts time.Time `json:"starts_at"`
	Status string    `json:"status"`
}

func strictBody(w http.ResponseWriter, r *http.Request, v any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2048))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(&struct{}{}) != io.EOF {
		writeError(w, 400, "invalid_body")
		return false
	}
	return true
}

func (s *Server) visitRoutes(m *http.ServeMux) {
	// Only constant schema names enter queries. No PHI or free-text fields.
	for _, area := range []careArea{{"clinical", "care_delivery"}, {"psychological", "psychological_support"}} {
		for _, staff := range []bool{false, true} {
			purpose, path := "self_access", "/v1/"+area.schema+"/visits"
			patterns := []string{"GET " + path, "POST " + path, "PATCH " + path + "/{id}"}
			if staff {
				purpose = area.purpose
				path += "/assigned"
				patterns = []string{"GET " + path, "PATCH " + path + "/{id}"}
			}
			for _, pattern := range patterns {
				m.Handle(pattern, s.protectAction(purpose, "care_visit", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					s.visits(w, r, area, purpose, staff)
				})))
			}
		}
	}
}

func (s *Server) visits(w http.ResponseWriter, r *http.Request, a careArea, purpose string, staff bool) {
	p, tx, ctx := getP(r), getTx(r), r.Context()
	if strings.EqualFold(strings.TrimSpace(os.Getenv("APP_ENV")), "production") || os.Getenv("HART_CARE_SANDBOX_TENANT") != p.TenantID {
		writeError(w, 503, "care_sandbox_disabled")
		return
	}
	action := map[string]string{"GET": "read", "POST": "create", "PATCH": "update"}[r.Method]
	if r.Method == "HEAD" {
		action = "read"
	}
	resource := authz.Resource{Type: "visit", TenantID: p.TenantID, Sensitivity: a.schema}
	if !staff {
		resource.OwnerID = p.UserID
	}
	if !s.authorize(p, action, resource, purpose, p.MFA) {
		writeError(w, 403, "visit_access_denied")
		return
	}
	table := a.schema + ".visits"
	const fields = "id::text,format,starts_at,status"
	var result any
	var id string
	var err error
	status := 200
	switch action {
	case "read":
		offset := 0
		if page := r.URL.Query().Get("offset"); page != "" {
			offset, err = strconv.Atoi(page)
			if err != nil || offset < 0 || offset > 1000000 {
				writeError(w, 400, "invalid_offset")
				return
			}
		}
		rows, e := tx.Query(ctx, "SELECT "+fields+" FROM "+table+" ORDER BY (status IN ('requested','confirmed')) DESC,starts_at DESC,id LIMIT 101 OFFSET $1", offset)
		if e != nil {
			writeError(w, 500, "visit_read_failed")
			return
		}
		entries, e := pgx.CollectRows(rows, pgx.RowToStructByPos[visit])
		if e != nil {
			writeError(w, 500, "visit_read_failed")
			return
		}
		more := len(entries) > 100
		if more {
			entries = entries[:100]
		}
		result = map[string]any{"items": entries, "more": more}
	case "create":
		var input struct {
			Format  string    `json:"format"`
			Consent string    `json:"consent"`
			Starts  time.Time `json:"starts_at"`
		}
		if !strictBody(w, r, &input) {
			return
		}
		if input.Consent != "visit-v1" || (input.Format != "remote" && input.Format != "onsite") || !input.Starts.Equal(input.Starts.Truncate(time.Hour)) || !input.Starts.After(time.Now()) || input.Starts.After(time.Now().Add(90*24*time.Hour)) {
			writeError(w, 422, "invalid_visit")
			return
		}
		err = tx.QueryRow(ctx, `INSERT INTO `+table+`(veteran_id,specialist,format,consent,starts_at)
   SELECT a.veteran_id,a.specialist,$1,$2,$3 FROM authz.care_routes a
   JOIN veteran.profiles v ON v.id=a.veteran_id AND v.tenant_id=a.tenant_id
   WHERE v.user_id=authz.current_user_id() AND a.purpose=$4 AND a.expires_at>$3
    AND authz.valid_route(a.veteran_id,a.specialist,a.purpose) RETURNING id::text`, input.Format, input.Consent, input.Starts, a.purpose).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 409, "no_active_specialist")
			return
		}
		result = map[string]string{"id": id, "status": "requested"}
		status = 201
	case "update":
		var input struct {
			Status string `json:"status"`
		}
		if !strictBody(w, r, &input) {
			return
		}
		id = r.PathValue("id")
		if _, e := uuid.Parse(id); e != nil {
			writeError(w, 400, "invalid_visit_id")
			return
		}
		if (!staff && input.Status != "withdrawn") || (staff && !slices.Contains([]string{"confirmed", "declined", "completed", "cancelled"}, input.Status)) {
			writeError(w, 422, "invalid_decision")
			return
		}
		err = tx.QueryRow(ctx, "UPDATE "+table+" SET status=$1 WHERE id=$2 RETURNING id::text", input.Status, id).Scan(&id)
		if errors.Is(err, pgx.ErrNoRows) {
			writeError(w, 404, "visit_not_found")
			return
		}
		action = input.Status
		result = map[string]string{"id": id, "status": action}
	}
	if err != nil {
		var pe *pgconn.PgError
		if errors.As(err, &pe) && (pe.Code == "23505" || pe.Code == "23514") {
			writeError(w, 409, "visit_conflict")
			return
		}
		writeError(w, 500, "visit_operation_failed")
		return
	}
	if s.audit(ctx, tx, p, action, "visit", id, p.RequestID) != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, status, result)
}
