package httpapi

import (
	"net/http"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
)

type legalAssignmentQueueItem struct {
	ID         string    `json:"id"`
	MatterCode string    `json:"matter_code"`
	Status     string    `json:"status"`
	CreatedAt  time.Time `json:"created_at"`
}

func (s *Server) listLegalAssignmentQueue(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "assign", authz.Resource{Type: "legal_matter", TenantID: p.TenantID, Sensitivity: "standard"}, "legal_assistance", false) {
		writeError(w, 403, "legal_assignment_denied")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id::text,matter_code,status,created_at
 FROM legal.matters
 WHERE tenant_id=$1::uuid AND assigned_to IS NULL
 ORDER BY created_at ASC LIMIT 100`, p.TenantID)
	if err != nil {
		writeError(w, 500, "legal_assignment_queue_failed")
		return
	}
	defer rows.Close()
	items := []legalAssignmentQueueItem{}
	for rows.Next() {
		var v legalAssignmentQueueItem
		if err := rows.Scan(&v.ID, &v.MatterCode, &v.Status, &v.CreatedAt); err != nil {
			writeError(w, 500, "legal_assignment_queue_failed")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "legal_assignment_queue_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list_assignment_queue", "legal_matter", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
