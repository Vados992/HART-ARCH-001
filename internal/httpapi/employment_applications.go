package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const employmentConsentVersion = "1.0"
const employmentConsentText = "I authorize HART to record my interest in the selected opportunity. This record remains inside HART and is not sent to the employer by this endpoint. I can withdraw it while its status is submitted."

type employmentApplication struct {
	ID               string    `json:"id"`
	OpportunityID    string    `json:"opportunity_id"`
	OpportunityTitle string    `json:"opportunity_title"`
	Status           string    `json:"status"`
	ConsentVersion   string    `json:"consent_version"`
	ConsentedAt      time.Time `json:"consented_at"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
type employmentApplicationInput struct {
	OpportunityID  string `json:"opportunity_id"`
	ConsentVersion string `json:"consent_version"`
	Accepted       bool   `json:"accepted"`
}

func (s *Server) employmentConsent(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"version": employmentConsentVersion, "text": employmentConsentText, "disclosure": "No employer receives this application from this endpoint."})
}

func (s *Server) listEmploymentApplications(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "employment_application", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "employment_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id::text,opportunity_id::text,opportunity_title_snapshot,status,consent_version,consented_at,created_at,updated_at
 FROM employment.applications
 WHERE veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid)
 ORDER BY created_at DESC LIMIT 50`, p.UserID, p.TenantID)
	if err != nil {
		writeError(w, 500, "employment_application_query_failed")
		return
	}
	defer rows.Close()
	items := []employmentApplication{}
	for rows.Next() {
		var v employmentApplication
		if err := rows.Scan(&v.ID, &v.OpportunityID, &v.OpportunityTitle, &v.Status, &v.ConsentVersion, &v.ConsentedAt, &v.CreatedAt, &v.UpdatedAt); err != nil {
			writeError(w, 500, "employment_application_scan_failed")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "employment_application_query_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list", "employment_application", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "external_delivery": false})
}

func (s *Server) createEmploymentApplication(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "create", authz.Resource{Type: "employment_application", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "employment_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<10)
	var in employmentApplicationInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	if _, err := uuid.Parse(in.OpportunityID); err != nil {
		writeError(w, 400, "opportunity_id_invalid")
		return
	}
	if !in.Accepted || in.ConsentVersion != employmentConsentVersion {
		writeError(w, 400, "current_employment_consent_required")
		return
	}
	var veteranID string
	err := tx.QueryRow(r.Context(), `SELECT id::text FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid`, p.UserID, p.TenantID).Scan(&veteranID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 409, "veteran_profile_required")
		return
	}
	if err != nil {
		writeError(w, 500, "profile_query_failed")
		return
	}
	var opportunityTitle string
	err = tx.QueryRow(r.Context(), `SELECT title FROM employment.opportunities
 WHERE id=$1::uuid AND tenant_id=$2::uuid AND active=true`, in.OpportunityID, p.TenantID).Scan(&opportunityTitle)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "active_opportunity_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "employment_opportunity_query_failed")
		return
	}
	var v employmentApplication
	err = tx.QueryRow(r.Context(), `INSERT INTO employment.applications(veteran_id,tenant_id,opportunity_id,status,consent_version,consented_at)
 VALUES($1::uuid,$2::uuid,$3::uuid,'submitted',$4,now())
 RETURNING id::text,opportunity_id::text,opportunity_title_snapshot,status,consent_version,consented_at,created_at,updated_at`,
		veteranID, p.TenantID, in.OpportunityID, employmentConsentVersion).
		Scan(&v.ID, &v.OpportunityID, &v.OpportunityTitle, &v.Status, &v.ConsentVersion, &v.ConsentedAt, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 403, "employment_application_create_denied")
		return
	}
	if err = s.audit(r.Context(), tx, p, "create", "employment_application", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 201, map[string]any{"application": v, "external_delivery": false})
}

func (s *Server) withdrawEmploymentApplication(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "employment_application_id_invalid")
		return
	}
	if !s.authorize(p, "update", authz.Resource{Type: "employment_application", ID: id, TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "employment_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	var current string
	err := tx.QueryRow(r.Context(), `SELECT status FROM employment.applications
 WHERE id=$1::uuid AND veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$2::uuid AND tenant_id=$3::uuid)
 FOR UPDATE`, id, p.UserID, p.TenantID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "employment_application_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "employment_application_query_failed")
		return
	}
	if current != "submitted" {
		writeError(w, 409, "employment_application_transition_not_allowed")
		return
	}
	var v employmentApplication
	err = tx.QueryRow(r.Context(), `UPDATE employment.applications SET status='withdrawn'
 WHERE id=$1::uuid
 RETURNING id::text,opportunity_id::text,opportunity_title_snapshot,status,consent_version,consented_at,created_at,updated_at`, id).
		Scan(&v.ID, &v.OpportunityID, &v.OpportunityTitle, &v.Status, &v.ConsentVersion, &v.ConsentedAt, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 500, "employment_application_update_failed")
		return
	}
	if err = s.audit(r.Context(), tx, p, "withdraw", "employment_application", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}
