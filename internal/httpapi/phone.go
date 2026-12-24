package httpapi

import (
	"crypto/sha256"
	"net/http"
	"os"

	"github.com/Vados992/HART-ARCH-001/internal/push"
)

func (s *Server) phone(w http.ResponseWriter, r *http.Request) {
	p, tx, ctx := getP(r), getTx(r), r.Context()
	if !p.MFA || !hasRole(p.Roles, "veteran", "registration_operator") {
		writeError(w, 403, "device_access_denied")
		return
	}
	if _, err := tx.Exec(ctx, "DELETE FROM authz.phones WHERE user_id=authz.current_user_id() AND tenant_id=authz.current_tenant_id()"); err != nil {
		writeError(w, 500, "device_write_failed")
		return
	}
	if r.Method == "PUT" {
		if os.Getenv("HART_PUSH_TENANT") != p.TenantID || (hasRole(p.Roles, "registration_operator") && p.TenantID != s.registrationTenant) {
			writeError(w, 503, "push_disabled")
			return
		}
		var in struct {
			Token   string `json:"token"`
			Consent bool   `json:"consent"`
		}
		if !strictBody(w, r, &in) {
			return
		}
		if !in.Consent {
			writeError(w, 422, "consent_required")
			return
		}
		address, err := push.Seal(in.Token, p.TenantID, p.UserID)
		if err != nil {
			writeError(w, 422, "invalid_or_unavailable_device")
			return
		}
		digest := sha256.Sum256([]byte(in.Token))
		if _, err = tx.Exec(ctx, "INSERT INTO authz.phones(address,fingerprint) VALUES($1,$2)", address, digest[:]); err != nil {
			writeError(w, 409, "device_unavailable")
			return
		}
	}
	if s.audit(ctx, tx, p, r.Method, "phone", "", p.RequestID) != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]bool{"registered": r.Method == "PUT"})
}
