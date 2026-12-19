package httpapi

import (
	"net/http"
	"strconv"
	"time"
)

// The feed contains no free text or identity claims. Case RLS is evaluated
// again at read time, so assignments and revocations affect historical events.
func (s *Server) notifications(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !hasRole(p.Roles, "veteran", "coordinator", "admin", "social_worker", "legal_advisor", "employer_partner") {
		writeError(w, 403, "forbidden")
		return
	}
	var before int64 = 1<<63 - 1
	if raw := r.URL.Query().Get("before"); raw != "" {
		var err error
		before, err = strconv.ParseInt(raw, 10, 64)
		if err != nil || before < 1 {
			writeError(w, 400, "invalid_cursor")
			return
		}
	}
	rows, err := tx.Query(r.Context(), `SELECT seq,case_id::text,reason,occurred_at FROM public.case_events WHERE tenant_id=$1 AND seq<$2 ORDER BY seq DESC LIMIT 50`, p.TenantID, before)
	if err != nil {
		writeError(w, 500, "notification_query_failed")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	for rows.Next() {
		var seq int64
		var id, kind string
		var at time.Time
		if rows.Scan(&seq, &id, &kind, &at) != nil {
			writeError(w, 500, "notification_scan_failed")
			return
		}
		items = append(items, map[string]any{"cursor": strconv.FormatInt(seq, 10), "case_id": id, "event": kind, "at": at})
	}
	if rows.Err() != nil || s.audit(r.Context(), tx, p, "list", "notifications", "", p.RequestID) != nil {
		writeError(w, 500, "notification_read_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
