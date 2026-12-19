package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type recoveryPlan struct {
	ID        string    `json:"id"`
	Status    string    `json:"status"`
	Goals     []string  `json:"goals"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
}

type recoveryPlanInput struct {
	Goals []string `json:"goals"`
}
type recoveryStatusInput struct {
	Status string `json:"status"`
}

var recoveryGoalCodes = map[string]bool{
	"mobility": true, "daily_living": true, "education": true, "employment": true,
	"housing": true, "social_connection": true, "legal_support": true, "benefits_access": true,
	"community_participation": true,
}

func (s *Server) listRecoveryPlans(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "recovery_plan", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "self_access", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id::text,status,goals::text,created_at,updated_at
 FROM recovery.plans
 WHERE veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid)
 ORDER BY created_at DESC LIMIT 50`, p.UserID, p.TenantID)
	if err != nil {
		writeError(w, 500, "recovery_query_failed")
		return
	}
	defer rows.Close()
	items := []recoveryPlan{}
	for rows.Next() {
		var v recoveryPlan
		var raw string
		if err := rows.Scan(&v.ID, &v.Status, &raw, &v.CreatedAt, &v.UpdatedAt); err != nil {
			writeError(w, 500, "recovery_scan_failed")
			return
		}
		if err := json.Unmarshal([]byte(raw), &v.Goals); err != nil {
			writeError(w, 500, "recovery_data_invalid")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "recovery_query_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list", "recovery_plan", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) listAssignedRecoveryPlans(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "recovery_plan", TenantID: p.TenantID, AssignedUserID: p.UserID, Sensitivity: "standard"}, "case_management", false) {
		writeError(w, 403, "coordinator_assignment_required")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id::text,status,goals::text,created_at,updated_at
 FROM recovery.plans
 WHERE tenant_id=$1::uuid AND authz.has_veteran_assignment(veteran_id,'case_management')
 ORDER BY created_at DESC LIMIT 100`, p.TenantID)
	if err != nil {
		writeError(w, 500, "recovery_queue_query_failed")
		return
	}
	defer rows.Close()
	items := []recoveryPlan{}
	for rows.Next() {
		var v recoveryPlan
		var raw string
		if err := rows.Scan(&v.ID, &v.Status, &raw, &v.CreatedAt, &v.UpdatedAt); err != nil {
			writeError(w, 500, "recovery_queue_scan_failed")
			return
		}
		if err := json.Unmarshal([]byte(raw), &v.Goals); err != nil {
			writeError(w, 500, "recovery_data_invalid")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "recovery_queue_query_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list_assigned", "recovery_plan", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) reviewAssignedRecoveryPlanStatus(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "recovery_plan_id_invalid")
		return
	}
	if !hasRole(p.Roles, "coordinator") {
		writeError(w, 403, "coordinator_role_required")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<10)
	var in recoveryStatusInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	in.Status = strings.TrimSpace(in.Status)
	var current string
	err := tx.QueryRow(r.Context(), `SELECT status FROM recovery.plans WHERE id=$1::uuid AND tenant_id=$2::uuid FOR UPDATE`, id, p.TenantID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "recovery_plan_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "recovery_query_failed")
		return
	}
	if !s.authorize(p, "update", authz.Resource{Type: "recovery_plan", ID: id, TenantID: p.TenantID, AssignedUserID: p.UserID, Sensitivity: "standard"}, "case_management", false) {
		writeError(w, 403, "coordinator_assignment_required")
		return
	}
	if !validCoordinatorRecoveryTransition(current, in.Status) {
		writeError(w, 409, "recovery_transition_not_allowed")
		return
	}
	var v recoveryPlan
	var raw string
	err = tx.QueryRow(r.Context(), `UPDATE recovery.plans SET status=$2 WHERE id=$1::uuid
 RETURNING id::text,status,goals::text,created_at,updated_at`, id, in.Status).Scan(&v.ID, &v.Status, &raw, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 500, "recovery_update_failed")
		return
	}
	if err = json.Unmarshal([]byte(raw), &v.Goals); err != nil {
		writeError(w, 500, "recovery_data_invalid")
		return
	}
	if err = s.audit(r.Context(), tx, p, "review_status", "recovery_plan", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) createRecoveryPlan(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "create", authz.Resource{Type: "recovery_plan", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "self_access", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var in recoveryPlanInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	if err := validateRecoveryGoals(in.Goals); err != nil {
		writeError(w, 400, "recovery_goals_invalid")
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
	goals, _ := json.Marshal(in.Goals)
	var v recoveryPlan
	var raw string
	err = tx.QueryRow(r.Context(), `INSERT INTO recovery.plans(veteran_id,tenant_id,status,goals,created_by)
 VALUES($1::uuid,$2::uuid,'draft',$3::jsonb,$4::uuid)
 RETURNING id::text,status,goals::text,created_at,updated_at`, veteranID, p.TenantID, string(goals), p.UserID).Scan(&v.ID, &v.Status, &raw, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 403, "recovery_create_denied")
		return
	}
	if err = json.Unmarshal([]byte(raw), &v.Goals); err != nil {
		writeError(w, 500, "recovery_data_invalid")
		return
	}
	if err = s.audit(r.Context(), tx, p, "create", "recovery_plan", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 201, v)
}

func (s *Server) updateRecoveryPlanStatus(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "recovery_plan_id_invalid")
		return
	}
	if !s.authorize(p, "update", authz.Resource{Type: "recovery_plan", ID: id, TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "self_access", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<10)
	var in recoveryStatusInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	in.Status = strings.TrimSpace(in.Status)
	var current string
	err := tx.QueryRow(r.Context(), `SELECT status FROM recovery.plans
 WHERE id=$1::uuid AND veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$2::uuid AND tenant_id=$3::uuid)
 FOR UPDATE`, id, p.UserID, p.TenantID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "recovery_plan_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "recovery_query_failed")
		return
	}
	if !validRecoveryTransition(current, in.Status) {
		writeError(w, 409, "recovery_transition_not_allowed")
		return
	}
	var v recoveryPlan
	var raw string
	err = tx.QueryRow(r.Context(), `UPDATE recovery.plans SET status=$2 WHERE id=$1::uuid
 RETURNING id::text,status,goals::text,created_at,updated_at`, id, in.Status).Scan(&v.ID, &v.Status, &raw, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 500, "recovery_update_failed")
		return
	}
	if err = json.Unmarshal([]byte(raw), &v.Goals); err != nil {
		writeError(w, 500, "recovery_data_invalid")
		return
	}
	if err = s.audit(r.Context(), tx, p, "update_status", "recovery_plan", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}

func validateRecoveryGoals(goals []string) error {
	if len(goals) == 0 || len(goals) > 9 {
		return errors.New("one to nine goal codes required")
	}
	seen := map[string]bool{}
	for _, goal := range goals {
		if goal != strings.TrimSpace(goal) || !recoveryGoalCodes[goal] || seen[goal] {
			return errors.New("unsupported or duplicate recovery goal")
		}
		seen[goal] = true
	}
	return nil
}
func validRecoveryTransition(current, next string) bool {
	switch current {
	case "draft":
		return next == "active" || next == "cancelled"
	case "active":
		return next == "paused" || next == "completed"
	case "paused":
		return next == "active" || next == "cancelled"
	default:
		return false
	}
}

func validCoordinatorRecoveryTransition(current, next string) bool {
	switch current {
	case "draft":
		return next == "active"
	case "active":
		return next == "paused" || next == "completed"
	case "paused":
		return next == "active" || next == "completed"
	default:
		return false
	}
}
