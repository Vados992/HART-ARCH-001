package httpapi

import (
	"net/http"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
)

type employmentOpportunity struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

func (s *Server) listEmploymentOpportunities(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "employment_opportunity", TenantID: p.TenantID, Sensitivity: "standard"}, "employment_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT id::text,title,description
 FROM employment.opportunities
 WHERE tenant_id=authz.current_tenant_id() AND active=true
 ORDER BY title LIMIT 100`)
	if err != nil {
		writeError(w, 500, "employment_directory_unavailable")
		return
	}
	defer rows.Close()
	items := []employmentOpportunity{}
	for rows.Next() {
		var v employmentOpportunity
		if err := rows.Scan(&v.ID, &v.Title, &v.Description); err != nil {
			writeError(w, 500, "employment_directory_scan_failed")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "employment_directory_unavailable")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list", "employment_opportunity_directory", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "note": "Opportunity discovery only; applications are recorded inside HART and are not sent to employers. Matching is not available in this release."})
}
