package httpapi

import (
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/Vados992/HART-ARCH-001/internal/ai"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

const partnerReferralConsentVersion = "1.0"

var partnerReferralServiceTypes = map[string]bool{"social": true, "legal": true, "employment": true, "education": true, "housing": true, "benefits": true}

const partnerReferralConsentText = "I authorize HART to record this referral request for the selected verified organization. This request is stored inside HART only; it is not transmitted to the organization by this endpoint. I can withdraw the request while it remains submitted."

type partnerOrganization struct {
	ID           string   `json:"id"`
	Name         string   `json:"name"`
	ServiceTypes []string `json:"service_types"`
}
type partnerReferral struct {
	ID               string    `json:"id"`
	OrganizationID   string    `json:"organization_id"`
	OrganizationName string    `json:"organization_name"`
	ServiceType      string    `json:"service_type"`
	Status           string    `json:"status"`
	ConsentVersion   string    `json:"consent_version"`
	ConsentedAt      time.Time `json:"consented_at"`
	CreatedAt        time.Time `json:"created_at"`
	UpdatedAt        time.Time `json:"updated_at"`
}
type partnerReferralInput struct {
	OrganizationID string `json:"organization_id"`
	ServiceType    string `json:"service_type"`
	ConsentVersion string `json:"consent_version"`
	Accepted       bool   `json:"accepted"`
}
type partnerReferralStatusInput struct {
	Status string `json:"status"`
}

func (s *Server) partnerReferralConsent(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"version": partnerReferralConsentVersion, "text": partnerReferralConsentText, "disclosure": "No external organization receives this referral from this endpoint."})
}

func (s *Server) listPartnerOrganizations(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "service_directory", TenantID: p.TenantID, Sensitivity: "standard"}, "social_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	serviceType, err := ai.NormalizeServiceType(r.URL.Query().Get("service_type"))
	if err != nil || (serviceType != "" && !partnerReferralServiceTypes[serviceType]) {
		writeError(w, 400, "service_type_invalid")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT o.id::text,o.name,
 ARRAY(SELECT u.service_type FROM unnest(o.service_types) AS u(service_type)
       WHERE u.service_type=ANY(ARRAY['social','legal','employment','education','housing','benefits']::text[]))
 FROM partners.organizations o
 WHERE o.tenant_id=$1::uuid AND o.verified_at IS NOT NULL
   AND o.service_types && ARRAY['social','legal','employment','education','housing','benefits']::text[]
   AND ($2='' OR $2=ANY(o.service_types))
 ORDER BY o.name LIMIT 100`, p.TenantID, serviceType)
	if err != nil {
		writeError(w, 500, "partner_directory_unavailable")
		return
	}
	defer rows.Close()
	items := []partnerOrganization{}
	for rows.Next() {
		var v partnerOrganization
		if err := rows.Scan(&v.ID, &v.Name, &v.ServiceTypes); err != nil {
			writeError(w, 500, "partner_directory_scan_failed")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "partner_directory_unavailable")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list", "partner_directory", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}

func (s *Server) listPartnerReferrals(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "partner_referral", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "social_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT r.id::text,r.organization_id::text,r.organization_name_snapshot,r.service_type,r.status,r.consent_version,r.consented_at,r.created_at,r.updated_at
 FROM partners.referrals r
 WHERE r.veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid)
 ORDER BY r.created_at DESC LIMIT 50`, p.UserID, p.TenantID)
	if err != nil {
		writeError(w, 500, "partner_referral_query_failed")
		return
	}
	defer rows.Close()
	items := []partnerReferral{}
	for rows.Next() {
		var v partnerReferral
		if err := rows.Scan(&v.ID, &v.OrganizationID, &v.OrganizationName, &v.ServiceType, &v.Status, &v.ConsentVersion, &v.ConsentedAt, &v.CreatedAt, &v.UpdatedAt); err != nil {
			writeError(w, 500, "partner_referral_scan_failed")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "partner_referral_query_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "list", "partner_referral", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "external_delivery": false})
}

func (s *Server) createPartnerReferral(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "create", authz.Resource{Type: "partner_referral", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "social_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 2<<10)
	var in partnerReferralInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	if _, err := uuid.Parse(in.OrganizationID); err != nil {
		writeError(w, 400, "organization_id_invalid")
		return
	}
	serviceType, err := ai.NormalizeServiceType(in.ServiceType)
	if err != nil || serviceType == "" || !partnerReferralServiceTypes[serviceType] {
		writeError(w, 400, "service_type_invalid")
		return
	}
	if !in.Accepted || in.ConsentVersion != partnerReferralConsentVersion {
		writeError(w, 400, "current_referral_consent_required")
		return
	}
	var veteranID string
	err = tx.QueryRow(r.Context(), `SELECT id::text FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid`, p.UserID, p.TenantID).Scan(&veteranID)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 409, "veteran_profile_required")
		return
	}
	if err != nil {
		writeError(w, 500, "profile_query_failed")
		return
	}
	var organizationName string
	err = tx.QueryRow(r.Context(), `SELECT name FROM partners.organizations
 WHERE id=$1::uuid AND tenant_id=$2::uuid AND verified_at IS NOT NULL AND $3=ANY(service_types)`, in.OrganizationID, p.TenantID, serviceType).Scan(&organizationName)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "verified_partner_or_service_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "partner_directory_unavailable")
		return
	}
	var v partnerReferral
	err = tx.QueryRow(r.Context(), `INSERT INTO partners.referrals(veteran_id,tenant_id,organization_id,service_type,status,consent_version,consented_at)
 VALUES($1::uuid,$2::uuid,$3::uuid,$4,'submitted',$5,now())
 RETURNING id::text,organization_id::text,organization_name_snapshot,service_type,status,consent_version,consented_at,created_at,updated_at`,
		veteranID, p.TenantID, in.OrganizationID, serviceType, partnerReferralConsentVersion).
		Scan(&v.ID, &v.OrganizationID, &v.OrganizationName, &v.ServiceType, &v.Status, &v.ConsentVersion, &v.ConsentedAt, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 403, "partner_referral_create_denied")
		return
	}
	if err = s.audit(r.Context(), tx, p, "create", "partner_referral", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 201, map[string]any{"referral": v, "external_delivery": false})
}

func (s *Server) withdrawPartnerReferral(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	id := r.PathValue("id")
	if _, err := uuid.Parse(id); err != nil {
		writeError(w, 400, "partner_referral_id_invalid")
		return
	}
	if !s.authorize(p, "update", authz.Resource{Type: "partner_referral", ID: id, TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "social_support", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 1<<10)
	var in partnerReferralStatusInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	if strings.TrimSpace(in.Status) != "withdrawn" {
		writeError(w, 400, "only_withdrawal_is_available_to_self_service")
		return
	}
	var current string
	err := tx.QueryRow(r.Context(), `SELECT status FROM partners.referrals
 WHERE id=$1::uuid AND veteran_id=(SELECT id FROM veteran.profiles WHERE user_id=$2::uuid AND tenant_id=$3::uuid)
 FOR UPDATE`, id, p.UserID, p.TenantID).Scan(&current)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "partner_referral_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "partner_referral_query_failed")
		return
	}
	if current != "submitted" {
		writeError(w, 409, "partner_referral_transition_not_allowed")
		return
	}
	var v partnerReferral
	err = tx.QueryRow(r.Context(), `UPDATE partners.referrals r SET status='withdrawn'
 WHERE r.id=$1::uuid
 RETURNING r.id::text,r.organization_id::text,r.organization_name_snapshot,r.service_type,r.status,r.consent_version,r.consented_at,r.created_at,r.updated_at`, id).
		Scan(&v.ID, &v.OrganizationID, &v.OrganizationName, &v.ServiceType, &v.Status, &v.ConsentVersion, &v.ConsentedAt, &v.CreatedAt, &v.UpdatedAt)
	if err != nil {
		writeError(w, 500, "partner_referral_update_failed")
		return
	}
	if err = s.audit(r.Context(), tx, p, "withdraw", "partner_referral", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}
