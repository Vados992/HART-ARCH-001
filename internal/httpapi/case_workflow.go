package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

type caseAssignmentInput struct {
	UserID       string `json:"user_id"`
	Relationship string `json:"relationship"`
}
type caseStatusInput struct {
	Outcome    string     `json:"outcome"`
	ResultNote string     `json:"result_note"`
	Reason     string     `json:"reason"`
	Priority   string     `json:"priority"`
	FollowUp   *time.Time `json:"follow_up_at"`
	Status     string     `json:"status"`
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
	if status != "review" && status != "assigned" && status != "in_progress" && status != "waiting" {
		writeError(w, 409, "review_required_or_case_finished")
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
	if _, err := tx.Exec(r.Context(), `INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT DO NOTHING`, assigneeSubject); err != nil {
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

	if _, err := tx.Exec(r.Context(), `UPDATE support_cases SET assigned_to=$2,status='assigned',reason='assigned',needs_alternative=false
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
	err := tx.QueryRow(r.Context(), `SELECT `+columns+` FROM support_cases WHERE id=$1::uuid AND tenant_id=$2::uuid FOR UPDATE`, id, p.TenantID).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID, &v.Priority, &v.DueAt, &v.FollowUp, &v.Outcome, &v.ResultNote, &v.Alternative)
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
	allowed := validCaseStatusTransition(v.Status, in.Status)
	if owner && !coordinator {
		allowed = allowed && v.Status == "resolved"
	}
	if in.Status == "closed" {
		allowed = allowed && owner && hasRole(p.Roles, "veteran") && v.Outcome != nil
	}
	if in.Status == "review" {
		allowed = allowed && coordinator
	}
	if v.Status == "assigned" {
		allowed = allowed && assigned
	}
	if v.Status == "closed" {
		allowed = allowed && coordinator && hasRole(p.Roles, "senior_coordinator") && in.Reason == "appeal" && time.Since(v.UpdatedAt) <= 30*24*time.Hour
	}
	if v.Status == "resolved" && !owner && !coordinator {
		allowed = false
	}
	priority := v.Priority
	if in.Priority != "" {
		if in.Status != "review" || (in.Priority != "P1" && in.Priority != "P2" && in.Priority != "P3" && in.Priority != "P4") {
			allowed = false
		}
		priority = in.Priority
	}
	if in.Status == "waiting" {
		allowed = allowed && in.FollowUp != nil && in.FollowUp.After(time.Now())
	} else if in.FollowUp != nil {
		allowed = false
	}
	reason := in.Status
	alternative := v.Alternative
	if in.Reason != "" {
		switch {
		case in.Reason == "partner_declined" && v.Status == "waiting" && in.Status == "in_progress":
			alternative = true
		case in.Reason == "appeal" && v.Status == "closed":
		default:
			allowed = false
		}
		reason = in.Reason
	}
	in.ResultNote = strings.TrimSpace(in.ResultNote)
	if in.Status == "resolved" {
		allowed = allowed && !alternative && (in.Outcome == "achieved" || in.Outcome == "partial" || in.Outcome == "not_achieved") && in.ResultNote != "" && utf8.RuneCountInString(in.ResultNote) <= 1000
	} else if in.Outcome != "" || in.ResultNote != "" {
		allowed = false
	}
	if !allowed {
		writeError(w, 409, "BUSINESS_RULE_VIOLATION")
		return
	}
	if in.ResultNote != "" {
		in.ResultNote, err = s.fields.seal(v.TenantID, v.ID, "result_note", in.ResultNote)
		if err != nil {
			writeError(w, 503, "protected_field_unavailable")
			return
		}
	}
	err = tx.QueryRow(r.Context(), `UPDATE support_cases SET status=$2,priority=$3,follow_up_at=$4,
 outcome=CASE WHEN $2='closed' THEN outcome ELSE nullif($5,'') END,
 result_note=CASE WHEN $2='closed' THEN result_note ELSE nullif($6,'') END,
 reason=$7,needs_alternative=$8 WHERE id=$1::uuid RETURNING `+columns, id, in.Status, priority, in.FollowUp, in.Outcome, in.ResultNote, reason, alternative).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID, &v.Priority, &v.DueAt, &v.FollowUp, &v.Outcome, &v.ResultNote, &v.Alternative)
	if err != nil {
		writeError(w, 500, "case_status_update_failed")
		return
	}
	if s.fields.reveal(&v) != nil {
		writeError(w, 503, "protected_field_unavailable")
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
		return next == "review"
	case "assigned", "waiting", "closed":
		return next == "in_progress"
	case "in_progress":
		return next == "waiting" || next == "resolved"
	case "resolved":
		return next == "closed" || next == "in_progress"
	}
	// review -> assigned is only available to the assignment operation.
	return false
}

func (s *Server) caseDetails(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "case_id_invalid")
		return
	}
	var v caseItem
	err := tx.QueryRow(r.Context(), `SELECT `+columns+` FROM support_cases WHERE id=$1 AND tenant_id=$2`, id, p.TenantID).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID, &v.Priority, &v.DueAt, &v.FollowUp, &v.Outcome, &v.ResultNote, &v.Alternative)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "case_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "case_query_failed")
		return
	}
	res := authz.Resource{Type: "support_case", ID: v.ID, TenantID: v.TenantID, Sensitivity: "standard", Attributes: map[string]string{"category": v.Category}}
	if v.CreatedBy == p.Subject {
		res.OwnerID = p.UserID
	}
	if v.AssignedTo != nil && *v.AssignedTo == p.Subject {
		res.AssignedUserID = p.UserID
	}
	if !s.authorize(p, "read", res, "case_management", false) {
		writeError(w, 404, "case_not_found")
		return
	}
	if s.fields.reveal(&v) != nil {
		writeError(w, 503, "protected_field_unavailable")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT status,reason,occurred_at FROM case_events WHERE case_id=$1 ORDER BY seq DESC LIMIT 100`, id)
	if err != nil {
		writeError(w, 500, "history_failed")
		return
	}
	defer rows.Close()
	events := []map[string]any{}
	for rows.Next() {
		var status, reason string
		var at time.Time
		if rows.Scan(&status, &reason, &at) != nil {
			writeError(w, 500, "history_failed")
			return
		}
		events = append(events, map[string]any{"status": status, "reason": reason, "at": at})
	}
	if rows.Err() != nil || s.audit(r.Context(), tx, p, "read", "support_case", v.ID, p.RequestID) != nil {
		writeError(w, 500, "history_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"case": v, "events": events})
}
