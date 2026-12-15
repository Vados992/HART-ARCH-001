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

type caseAssignmentInput struct {
	UserID       string `json:"user_id"`
	Relationship string `json:"relationship"`
}
type caseStatusInput struct {
	Status string `json:"status"`
}
type caseAssignmentResult struct {
	CaseID       string    `json:"case_id"`
	UserID       string    `json:"user_id"`
	Relationship string    `json:"relationship"`
	AssignedAt   time.Time `json:"assigned_at"`
}

var assignmentRole = map[string]string{
	"case_management":    "coordinator",
	"social_support":     "social_worker",
	"legal_assistance":   "legal_advisor",
	"employment_support": "employer_partner",
}

func (s *Server) assignCase(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "case_id_invalid")
		return
	}
	if !s.authorize(p, "assign", authz.Resource{Type: "support_case", ID: id, TenantID: p.TenantID, Sensitivity: "standard"}, "case_management", false) {
		writeError(w, 403, "case_assignment_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 4<<10)
	var in caseAssignmentInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	in.Relationship = strings.TrimSpace(in.Relationship)
	requiredRole, ok := assignmentRole[in.Relationship]
	if !ok {
		writeError(w, 400, "assignment_relationship_invalid")
		return
	}
	if _, err := uuid.Parse(in.UserID); err != nil {
		writeError(w, 400, "assignee_id_invalid")
		return
	}

	var createdBy, category, status string
	err := tx.QueryRow(r.Context(), `SELECT created_by,category,status FROM support_cases WHERE id=$1::uuid AND tenant_id=$2::uuid FOR UPDATE`, id, p.TenantID).Scan(&createdBy, &category, &status)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "case_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "case_query_failed")
		return
	}
	if status == "closed" {
		writeError(w, 409, "closed_case_cannot_be_assigned")
		return
	}
	if (in.Relationship == "social_support" && category != "social" && category != "navigation") || (in.Relationship == "legal_assistance" && category != "legal") || (in.Relationship == "employment_support" && category != "employment") {
		writeError(w, 409, "assignment_relationship_category_mismatch")
		return
	}

	var veteranID string
	err = tx.QueryRow(r.Context(), `SELECT v.id::text
 FROM authz.identities i
 JOIN veteran.profiles v ON v.user_id=i.user_id AND v.tenant_id=i.tenant_id
 WHERE i.subject=$1 AND i.tenant_id=$2::uuid AND i.active=true`, createdBy, p.TenantID).Scan(&veteranID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 409, "veteran_profile_required_for_assignment")
		return
	}
	if err != nil {
		writeError(w, 500, "veteran_lookup_failed")
		return
	}

	var assigneeSubject string
	err = tx.QueryRow(r.Context(), `SELECT i.subject
 FROM authz.identities i
 JOIN authz.user_roles ur ON ur.user_id=i.user_id AND (ur.tenant_id IS NULL OR ur.tenant_id=i.tenant_id)
 JOIN authz.roles role ON role.id=ur.role_id
 WHERE i.user_id=$1::uuid AND i.tenant_id=$2::uuid AND i.active=true AND role.code=$3
 LIMIT 1`, in.UserID, p.TenantID, requiredRole).Scan(&assigneeSubject)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 409, "assignee_not_provisioned_for_relationship")
		return
	}
	if err != nil {
		writeError(w, 500, "assignee_lookup_failed")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT(subject) DO NOTHING`, assigneeSubject); err != nil {
		writeError(w, 500, "assignee_initialization_failed")
		return
	}

	if _, err := tx.Exec(r.Context(), `UPDATE authz.case_assignments
 SET active=false,revoked_at=now()
 WHERE case_id=$1::uuid AND tenant_id=$2::uuid AND active=true`, id, p.TenantID); err != nil {
		writeError(w, 500, "case_assignment_revoke_failed")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO authz.case_assignments(case_id,user_id,tenant_id,active,relationship,assigned_by,assigned_at,revoked_at)
 VALUES($1::uuid,$2::uuid,$3::uuid,true,$4,$5::uuid,now(),NULL)
 ON CONFLICT(case_id,user_id) DO UPDATE SET active=true,relationship=EXCLUDED.relationship,
 assigned_by=EXCLUDED.assigned_by,assigned_at=now(),revoked_at=NULL`, id, in.UserID, p.TenantID, in.Relationship, p.UserID); err != nil {
		writeError(w, 500, "case_assignment_write_failed")
		return
	}

	if _, err := tx.Exec(r.Context(), `UPDATE authz.veteran_assignments
 SET active=false,valid_until=now()
 WHERE veteran_id=$1::uuid AND tenant_id=$2::uuid AND relationship=$3 AND active=true AND user_id<>$4::uuid`, veteranID, p.TenantID, in.Relationship, in.UserID); err != nil {
		writeError(w, 500, "veteran_assignment_revoke_failed")
		return
	}
	if _, err := tx.Exec(r.Context(), `INSERT INTO authz.veteran_assignments(veteran_id,user_id,tenant_id,relationship,active,valid_from,valid_until)
 VALUES($1::uuid,$2::uuid,$3::uuid,$4,true,now(),NULL)
 ON CONFLICT(veteran_id,user_id,relationship) DO UPDATE SET active=true,valid_from=now(),valid_until=NULL`, veteranID, in.UserID, p.TenantID, in.Relationship); err != nil {
		writeError(w, 500, "veteran_assignment_write_failed")
		return
	}

	if _, err := tx.Exec(r.Context(), `UPDATE support_cases SET assigned_to=$2,status=CASE WHEN status='open' THEN 'in_progress' ELSE status END
 WHERE id=$1::uuid AND tenant_id=$3::uuid`, id, assigneeSubject, p.TenantID); err != nil {
		writeError(w, 500, "case_assignment_update_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "assign", "support_case", id, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, caseAssignmentResult{CaseID: id, UserID: in.UserID, Relationship: in.Relationship, AssignedAt: time.Now().UTC()})
}

func (s *Server) updateCaseStatus(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "case_id_invalid")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<10)
	var in caseStatusInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	in.Status = strings.TrimSpace(in.Status)
	var v caseItem
	err := tx.QueryRow(r.Context(), `SELECT `+columns+` FROM support_cases WHERE id=$1::uuid AND tenant_id=$2::uuid FOR UPDATE`, id, p.TenantID).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "case_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "case_query_failed")
		return
	}
	owner := v.CreatedBy == p.Subject
	assigned := v.AssignedTo != nil && *v.AssignedTo == p.Subject
	coordinator := hasRole(p.Roles, "coordinator") || hasRole(p.Roles, "admin")
	resource := authz.Resource{Type: "support_case", ID: v.ID, TenantID: p.TenantID, Sensitivity: "standard", Attributes: map[string]string{"category": v.Category}}
	if owner {
		resource.OwnerID = p.UserID
	}
	if assigned {
		resource.AssignedUserID = p.UserID
	}
	if !s.authorize(p, "update", resource, "case_management", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	allowed := false
	if owner && !coordinator {
		allowed = in.Status == "closed" && (v.Status == "open" || v.Status == "waiting" || v.Status == "resolved")
	} else {
		allowed = validCaseStatusTransition(v.Status, in.Status)
	}
	if !allowed {
		writeError(w, 409, "case_status_transition_not_allowed")
		return
	}
	err = tx.QueryRow(r.Context(), `UPDATE support_cases SET status=$2
 WHERE id=$1::uuid RETURNING `+columns, id, in.Status).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID)
	if err != nil {
		writeError(w, 500, "case_status_update_failed")
		return
	}
	if err = s.audit(r.Context(), tx, p, "update_status", "support_case", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}

func validCaseStatusTransition(current, next string) bool {
	switch current {
	case "open":
		return next == "in_progress" || next == "closed"
	case "in_progress":
		return next == "waiting" || next == "resolved"
	case "waiting":
		return next == "in_progress" || next == "resolved"
	case "resolved":
		return next == "in_progress" || next == "closed"
	default:
		return false
	}
}
