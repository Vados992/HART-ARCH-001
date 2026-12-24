package httpapi

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Vados992/HART-ARCH-001/internal/ai"
	"github.com/Vados992/HART-ARCH-001/internal/auth"
	"github.com/Vados992/HART-ARCH-001/internal/authz"
	"github.com/Vados992/HART-ARCH-001/internal/connectors"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type requestPrincipal struct {
	MFA       bool
	Subject   string
	UserID    string
	TenantID  string
	RequestID string
	Scopes    []string
	Roles     []string
}
type principalKey struct{}
type transactionKey struct{}
type Server struct {
	db                 *pgxpool.Pool
	verifier           *auth.Introspector
	connectors         connectors.Registry
	logger             *slog.Logger
	corsOrigin         string
	registrationTenant string
	fields             *FieldKeys
	release            string
	slots              chan struct{}
}

func New(db *pgxpool.Pool, v *auth.Introspector, c connectors.Registry, l *slog.Logger, origin string) http.Handler {
	return NewWithProtection(db, v, c, l, origin, nil, "")
}
func NewWithProtection(db *pgxpool.Pool, v *auth.Introspector, c connectors.Registry, l *slog.Logger, origin string, fields *FieldKeys, release string) http.Handler {
	s := &Server{slots: make(chan struct{}, 32), fields: fields, release: release, db: db, verifier: v, connectors: c, logger: l, corsOrigin: origin}
	if t, err := uuid.Parse(os.Getenv("HART_REGISTRATION_TENANT_ID")); err == nil && t != uuid.Nil {
		s.registrationTenant = t.String()
	}
	m := http.NewServeMux()
	s.visitRoutes(m)
	for _, method := range []string{"PUT", "DELETE"} {
		m.Handle(method+" /v1/phone", s.protectAction("self_access", "device_binding", http.HandlerFunc(s.phone)))
	}
	for _, method := range []string{"GET", "POST"} {
		m.Handle(method+" /v1/registration", s.protectAction("self_access", "registration_self", http.HandlerFunc(s.registration)))
	}
	m.Handle("GET /v1/operator/registrations", s.protectAction("administration", "registration_review", http.HandlerFunc(s.registrationQueue)))
	m.Handle("POST /v1/operator/registrations/{id}/decision", s.protectAction("administration", "registration_review", http.HandlerFunc(s.reviewRegistration)))
	m.HandleFunc("GET /healthz", s.health)
	m.HandleFunc("GET /readyz", s.ready)
	m.Handle("GET /v1/me", s.protect("self_access", http.HandlerFunc(s.me)))
	m.Handle("GET /v1/profile", s.protect("self_access", http.HandlerFunc(s.getProfile)))
	m.Handle("GET /v1/recovery/plans", s.protect("self_access", http.HandlerFunc(s.listRecoveryPlans)))
	m.Handle("GET /v1/recovery/assigned", s.protect("case_management", http.HandlerFunc(s.listAssignedRecoveryPlans)))
	m.Handle("PATCH /v1/recovery/assigned/{id}/status", s.protect("case_management", http.HandlerFunc(s.reviewAssignedRecoveryPlanStatus)))
	m.Handle("POST /v1/recovery/plans", s.protect("self_access", http.HandlerFunc(s.createRecoveryPlan)))
	m.Handle("GET /v1/social/applications", s.protect("self_access", http.HandlerFunc(s.listSocialApplications)))
	m.Handle("GET /v1/social/assigned", s.protect("social_support", http.HandlerFunc(s.listAssignedSocialApplications)))
	m.Handle("PATCH /v1/social/assigned/{id}/status", s.protect("social_support", http.HandlerFunc(s.reviewAssignedSocialApplication)))
	m.HandleFunc("GET /v1/partners/referral-consent", s.partnerReferralConsent)
	m.Handle("GET /v1/partners/organizations", s.protect("social_support", http.HandlerFunc(s.listPartnerOrganizations)))
	m.Handle("GET /v1/partners/referrals", s.protect("social_support", http.HandlerFunc(s.listPartnerReferrals)))
	m.Handle("POST /v1/partners/referrals", s.protect("social_support", http.HandlerFunc(s.createPartnerReferral)))
	m.Handle("PATCH /v1/partners/referrals/{id}", s.protect("social_support", http.HandlerFunc(s.withdrawPartnerReferral)))
	m.Handle("GET /v1/legal/matters", s.protect("legal_assistance", http.HandlerFunc(s.listLegalMatters)))
	m.Handle("POST /v1/legal/matters", s.protect("legal_assistance", http.HandlerFunc(s.createLegalMatter)))
	m.Handle("GET /v1/legal/assigned", s.protect("legal_assistance", http.HandlerFunc(s.listAssignedLegalMatters)))
	m.Handle("GET /v1/legal/assignment-queue", s.protectAction("legal_assistance", "assign_legal_matter", http.HandlerFunc(s.listLegalAssignmentQueue)))
	m.Handle("POST /v1/legal/matters/{id}/assign", s.protectAction("legal_assistance", "assign_legal_matter", http.HandlerFunc(s.assignLegalMatter)))
	m.Handle("PATCH /v1/legal/matters/{id}", s.protect("legal_assistance", http.HandlerFunc(s.updateLegalMatterStatus)))
	m.Handle("POST /v1/social/applications", s.protect("self_access", http.HandlerFunc(s.createSocialApplication)))
	m.Handle("PATCH /v1/social/applications/{id}", s.protect("self_access", http.HandlerFunc(s.updateSocialApplicationStatus)))
	m.Handle("PATCH /v1/recovery/plans/{id}", s.protect("self_access", http.HandlerFunc(s.updateRecoveryPlanStatus)))
	m.Handle("PUT /v1/profile", s.protect("self_access", http.HandlerFunc(s.updateProfile)))
	m.Handle("GET /v1/cases/{id}", s.protect("case_management", http.HandlerFunc(s.caseDetails)))
	m.Handle("POST /v1/cases/{id}/documents", s.protect("case_management", http.HandlerFunc(s.attach)))
	m.Handle("GET /v1/cases/{id}/documents", s.protect("case_management", http.HandlerFunc(s.documents)))
	m.Handle("GET /v1/documents/{id}", s.protect("case_management", http.HandlerFunc(s.download)))
	m.Handle("GET /v1/notifications", s.protect("case_management", http.HandlerFunc(s.notifications)))
	m.Handle("GET /v1/cases", s.protect("case_management", http.HandlerFunc(s.listCases)))
	m.Handle("POST /v1/cases", s.protect("case_management", http.HandlerFunc(s.createCase)))
	m.Handle("POST /v1/cases/{id}/assign", s.protectAction("case_management", "assign_case", http.HandlerFunc(s.assignCase)))
	m.Handle("PATCH /v1/cases/{id}/status", s.protectAction("case_management", "update_case_status", http.HandlerFunc(s.updateCaseStatus)))
	m.Handle("GET /v1/connectors/status", s.protect("administration", http.HandlerFunc(s.connectorStatus)))
	m.Handle("GET /v1/analytics/summary", s.protect("administration", http.HandlerFunc(s.analyticsSummary)))
	m.Handle("POST /v1/ai/navigation", s.protect("social_support", http.HandlerFunc(s.navigation)))
	m.Handle("GET /v1/ai/navigation", s.protect("social_support", http.HandlerFunc(s.navigation)))
	m.Handle("GET /v1/employment/opportunities", s.protect("employment_support", http.HandlerFunc(s.listEmploymentOpportunities)))
	m.HandleFunc("GET /v1/employment/consent", s.employmentConsent)
	m.Handle("GET /v1/employment/applications", s.protect("employment_support", http.HandlerFunc(s.listEmploymentApplications)))
	m.Handle("POST /v1/employment/applications", s.protect("employment_support", http.HandlerFunc(s.createEmploymentApplication)))
	m.Handle("PATCH /v1/employment/applications/{id}", s.protect("employment_support", http.HandlerFunc(s.withdrawEmploymentApplication)))
	return s.cors(m)
}

func (s *Server) cors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Content-Security-Policy", "default-src 'none'; frame-ancestors 'none'; base-uri 'none'")
		w.Header().Set("Cache-Control", "private, no-store")
		w.Header().Set("Vary", "Origin")
		o := r.Header.Get("Origin")
		if len(r.Header.Values("Origin")) > 1 || (o != "" && o != s.corsOrigin) {
			writeError(w, 403, "origin_denied")
			return
		}
		if o != "" && o == s.corsOrigin {
			w.Header().Set("Access-Control-Allow-Origin", o)
			w.Header().Set("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Request-ID, Idempotency-Key")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
		}
		if r.Method == "OPTIONS" {
			w.WriteHeader(204)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type bufferedResponse struct {
	header http.Header
	body   []byte
	status int
}

func newBufferedResponse() *bufferedResponse {
	return &bufferedResponse{header: make(http.Header), status: 200}
}
func (b *bufferedResponse) Header() http.Header { return b.header }
func (b *bufferedResponse) WriteHeader(s int) {
	if b.status == 200 {
		b.status = s
	}
}
func (b *bufferedResponse) Write(p []byte) (int, error) {
	b.body = append(b.body, p...)
	return len(p), nil
}
func flushBuffered(w http.ResponseWriter, b *bufferedResponse) {
	for k, v := range b.header {
		for _, x := range v {
			w.Header().Add(k, x)
		}
	}
	w.WriteHeader(b.status)
	_, _ = w.Write(b.body)
}

func (s *Server) protect(purpose string, next http.Handler) http.Handler {
	return s.protectAction(purpose, "request", next)
}
func (s *Server) protectAction(purpose, action string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "private, no-store")
		select {
		case s.slots <- struct{}{}:
			defer func() { <-s.slots }()
		default:
			w.Header().Set("Retry-After", "2")
			writeError(w, 429, "busy")
			return
		}
		ctxTimeout, cancel := context.WithTimeout(r.Context(), 14*time.Second)
		defer cancel()
		r = r.WithContext(ctxTimeout)
		if s.verifier.Deployed() && (s.fields == nil || s.release == "") {
			writeError(w, 503, "protection_unavailable")
			return
		}
		h := strings.TrimSpace(r.Header.Get("Authorization"))
		if len(r.Header.Values("Authorization")) != 1 || !strings.HasPrefix(h, "Bearer ") || len(h) <= 7 {
			writeError(w, 401, "bearer_token_required")
			return
		}
		token := strings.TrimSpace(strings.TrimPrefix(h, "Bearer "))
		p, err := s.verifier.Verify(r.Context(), token)
		if errors.Is(err, auth.ErrUnavailable) {
			writeError(w, 503, "identity_provider_unavailable_or_not_configured")
			return
		}
		if errors.Is(err, auth.ErrUnauthorized) {
			writeError(w, 401, "invalid_access_token")
			return
		}
		if err != nil {
			writeError(w, 503, "identity_provider_unavailable")
			return
		}

		// A verified but unmapped subject can access only its registration route.
		applicant := action == "registration_self"
		var userID, tenantID string
		if applicant {
			if s.registrationTenant == "" {
				writeError(w, 503, "registration_unavailable")
				return
			}
			if !p.MFA {
				writeError(w, 403, "mfa_required")
				return
			}
			var exists bool
			if err = s.db.QueryRow(r.Context(), "SELECT EXISTS(SELECT FROM authz.identities WHERE subject=$1)", p.Subject).Scan(&exists); err != nil {
				writeError(w, 503, "identity_mapping_unavailable")
				return
			}
			if exists {
				writeError(w, 409, "identity_already_registered")
				return
			}
			// Sentinel only within this transaction, never persisted as an identity.
			userID, tenantID = uuid.Nil.String(), s.registrationTenant
		} else {
			// Resolve the IdP subject through a pre-provisioned internal identity mapping.
			// The client cannot choose user_id, tenant_id, purpose, roles or step-up state.
			err = s.db.QueryRow(r.Context(), `SELECT user_id::text,tenant_id::text FROM authz.identities WHERE subject=$1 AND active=true`, p.Subject).Scan(&userID, &tenantID)
			if err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					writeError(w, 403, "identity_not_provisioned")
					return
				}
				writeError(w, 503, "identity_mapping_unavailable")
				return
			}
		}
		requestID := uuid.NewString()
		w.Header().Set("X-Request-ID", requestID)
		// Reserve outside the domain transaction so failed decisions still consume quota.
		var allowed, budget bool
		bucket := "general"
		switch {
		case action == "registration_review" && r.Method == "POST":
			bucket = "review"
		case action == "device_binding" && r.Method == "DELETE":
			bucket = "unbind"
		case action == "device_binding":
			bucket = "bind"
		}
		err = s.db.QueryRow(r.Context(), `SELECT authz.runtime_safe() AND authz.live_allowed($1,$2),authz.reserve_budget($1,$3,$4)`, tenantID, s.release, p.Subject, bucket).Scan(&allowed, &budget)
		if err != nil || !allowed {
			writeError(w, 503, "access_suspended")
			return
		}
		if !budget {
			w.Header().Set("Retry-After", "60")
			writeError(w, 429, "rate_limited")
			return
		}
		verified := authz.VerifiedContext{SubjectID: userID, TenantID: tenantID, ExternalSubject: p.Subject, Purpose: purpose, Action: action, RequestID: requestID, StepUpAuthenticated: p.MFA}
		tx, err := authz.BeginScopedTx(r.Context(), s.db, verified)
		if err != nil {
			writeError(w, 503, "scoped_transaction_unavailable")
			return
		}
		committed := false
		defer func() {
			if !committed {
				_ = tx.Rollback(context.Background())
			}
		}()
		roles := []string{}
		if !applicant {
			rows, err := tx.Query(r.Context(), `SELECT r.code FROM authz.user_roles ur JOIN authz.roles r ON r.id=ur.role_id WHERE ur.user_id=$1::uuid AND (ur.tenant_id IS NULL OR ur.tenant_id=$2::uuid) AND EXISTS(SELECT FROM authz.identities WHERE active AND user_id=$1::uuid AND tenant_id=$2::uuid AND subject=$3) ORDER BY r.code`, userID, tenantID, p.Subject)
			if err != nil {
				writeError(w, 503, "role_resolution_failed")
				return
			}

			for rows.Next() {
				var role string
				if err = rows.Scan(&role); err != nil {
					rows.Close()
					writeError(w, 503, "role_resolution_failed")
					return
				}
				roles = append(roles, role)
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				writeError(w, 503, "role_resolution_failed")
				return
			}
			if len(roles) == 0 || hasRole(roles, "sla_service", "analytics_service") {
				writeError(w, 403, "interactive_role_required")
				return
			}
		}
		principal := requestPrincipal{MFA: p.MFA, Subject: p.Subject, UserID: userID, TenantID: tenantID, RequestID: requestID, Scopes: p.Scopes, Roles: roles}
		ctx := context.WithValue(r.Context(), principalKey{}, principal)
		ctx = context.WithValue(ctx, transactionKey{}, tx)
		recorder := newBufferedResponse()
		// Enrolment is an isolated staff duty. A mixed binding must not open other workspaces.
		if hasRole(roles, "registration_operator") && (!p.MFA || len(roles) != 1 || (action != "device_binding" && action != "registration_review" && r.Pattern != "GET /v1/me" && r.Pattern != "GET /v1/connectors/status")) {
			writeError(recorder, 403, "registration_operator_scope")
		} else {
			next.ServeHTTP(recorder, r.WithContext(ctx))
		}
		// Error responses must not commit partial assignment, audit or domain writes.
		if recorder.status >= 400 {
			_ = tx.Rollback(context.Background())
			committed = true
			if recorder.status == 403 || recorder.status == 404 || recorder.status == 422 {
				// Roll back the failed application transaction before appending a denial.
				// Avoid holding two pool slots, and never capture the body or token.
				denied, err := authz.BeginScopedTx(r.Context(), s.db, verified)
				if err == nil {
					err = s.audit(r.Context(), denied, principal, "denied", r.Pattern, "", requestID)
					if err == nil {
						err = denied.Commit(r.Context())
					} else {
						_ = denied.Rollback(context.Background())
					}
				}
				if err != nil {
					s.logger.Error("denial audit failed", "route", r.Pattern)
				}
			}
			flushBuffered(w, recorder)
			return
		}
		if err = tx.Commit(r.Context()); err != nil {
			writeError(w, 500, "transaction_commit_failed")
			return
		}
		committed = true
		flushBuffered(w, recorder)
	})
}

func getP(r *http.Request) requestPrincipal {
	p, _ := r.Context().Value(principalKey{}).(requestPrincipal)
	return p
}
func getTx(r *http.Request) pgx.Tx { tx, _ := r.Context().Value(transactionKey{}).(pgx.Tx); return tx }
func (s *Server) health(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, 200, map[string]string{"status": "ok", "service": "hart-api"})
}
func (s *Server) ready(w http.ResponseWriter, r *http.Request) {
	c, x := context.WithTimeout(r.Context(), 2*time.Second)
	defer x()
	var ready bool
	if err := s.db.QueryRow(c, `SELECT authz.runtime_safe() AND current_user='hart_runtime'
 AND NOT EXISTS(SELECT FROM pg_roles WHERE rolname=current_user AND (rolsuper OR rolbypassrls))
 AND has_table_privilege('public.support_cases','SELECT')
 AND has_column_privilege('public.support_cases','status','UPDATE')
 AND has_table_privilege('public.case_events','SELECT')
 AND has_table_privilege('public.case_documents','SELECT')
 AND has_table_privilege('public.case_documents','INSERT')
 AND has_table_privilege('public.audit_events','INSERT')
 AND NOT has_table_privilege('public.audit_events','SELECT,UPDATE,DELETE')
 AND (SELECT count(*) FROM pg_class WHERE oid IN ('authz.registrations'::regclass,'authz.verification_events'::regclass,'authz.operator_alerts'::regclass) AND relrowsecurity AND relforcerowsecurity AND relowner<>current_user::regrole)=3
 AND NOT has_table_privilege('authz.identities','INSERT,UPDATE,DELETE')
 AND NOT has_table_privilege('authz.user_roles','INSERT,UPDATE,DELETE')
 AND to_regprocedure('authz.decide_registration(uuid,text,text,text)') IS NOT NULL
 AND to_regprocedure('authz.deadline_worker()') IS NOT NULL
 AND (SELECT count(*) FROM pg_class WHERE oid IN ('public.case_events'::regclass,'public.support_cases'::regclass,'public.audit_events'::regclass) AND relrowsecurity AND relforcerowsecurity AND relowner<>current_user::regrole)=3`).Scan(&ready); err != nil || !ready {
		writeError(w, 503, "database_unavailable")
		return
	}
	writeJSON(w, 200, map[string]string{"status": "ready"})
}
func (s *Server) ensureUser(c context.Context, tx pgx.Tx, sub string) error {
	_, e := tx.Exec(c, `INSERT INTO hart_users(subject) VALUES($1) ON CONFLICT DO NOTHING`, sub)
	return e
}
func (s *Server) audit(c context.Context, tx pgx.Tx, p requestPrincipal, action, kind, id, requestID string) error {
	_, e := tx.Exec(c, `INSERT INTO audit_events(actor_subject,action,resource_type,resource_id,request_id,tenant_id) VALUES($1,$2,$3,$4,$5,$6)`, p.Subject, action, kind, id, requestID, p.TenantID)
	return e
}
func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	p := getP(r)
	tx := getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "identity", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "self_access", false) {
		writeError(w, 403, "forbidden")
		return
	}
	if e := s.audit(r.Context(), tx, p, "read", "identity", p.Subject, p.RequestID); e != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"subject": p.Subject, "user_id": p.UserID, "tenant_id": p.TenantID, "roles": p.Roles, "scopes": p.Scopes})
}

type caseInput struct {
	Summary     string `json:"summary"`
	Contact     string `json:"preferred_contact"`
	Title       string `json:"title"`
	Description string `json:"description"`
	Category    string `json:"category"`
}
type caseItem struct {
	Priority        string     `json:"priority"`
	DueAt           time.Time  `json:"due_at"`
	FollowUp        *time.Time `json:"follow_up_at"`
	Outcome         *string    `json:"outcome"`
	ResultNote      *string    `json:"result_note"`
	Alternative     bool       `json:"needs_alternative"`
	ID              string     `json:"id"`
	Title           string     `json:"title"`
	Description     string     `json:"description"`
	Category        string     `json:"category"`
	Status          string     `json:"status"`
	CreatedBy       string     `json:"created_by"`
	AssignedTo      *string    `json:"assigned_to"`
	CreatedAt       time.Time  `json:"created_at"`
	UpdatedAt       time.Time  `json:"updated_at"`
	TenantID        string     `json:"-"`
	AssignedViaCase bool       `json:"-"`
}

const columns = `id::text,title,description,category,status,created_by,assigned_to,created_at,updated_at,tenant_id::text,priority,due_at,follow_up_at,outcome,result_note,needs_alternative`

type profileInput struct {
	DisplayName       string `json:"display_name"`
	PreferredLanguage string `json:"preferred_language"`
}
type profileView struct {
	ID                string    `json:"id"`
	DisplayName       string    `json:"display_name"`
	PreferredLanguage string    `json:"preferred_language"`
	CreatedAt         time.Time `json:"created_at"`
}

func (s *Server) getProfile(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	resource := authz.Resource{Type: "veteran_profile", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}
	if !s.authorize(p, "read", resource, "self_access", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	var v profileView
	err := tx.QueryRow(r.Context(), `SELECT id::text,display_name,preferred_language,created_at FROM veteran.profiles WHERE user_id=$1::uuid AND tenant_id=$2::uuid`, p.UserID, p.TenantID).Scan(&v.ID, &v.DisplayName, &v.PreferredLanguage, &v.CreatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		writeError(w, 404, "profile_not_found")
		return
	}
	if err != nil {
		writeError(w, 500, "profile_query_failed")
		return
	}
	v.DisplayName, err = s.fields.open(p.TenantID, p.UserID, "display_name", v.DisplayName)
	if err != nil {
		writeError(w, 503, "protected_field_unavailable")
		return
	}
	if err = s.audit(r.Context(), tx, p, "read", "veteran_profile", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}
func (s *Server) updateProfile(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "update", authz.Resource{Type: "veteran_profile", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "self_access", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 8<<10)
	var in profileInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if err := d.Decode(&in); err != nil || d.Decode(&struct{}{}) != io.EOF {
		writeError(w, 400, "invalid_json")
		return
	}
	in.DisplayName = strings.TrimSpace(in.DisplayName)
	in.PreferredLanguage = strings.TrimSpace(in.PreferredLanguage)
	if utf8.RuneCountInString(in.DisplayName) < 2 || utf8.RuneCountInString(in.DisplayName) > 120 {
		writeError(w, 400, "display_name_invalid")
		return
	}
	switch in.PreferredLanguage {
	case "uk", "en", "es", "pt", "ru":
	default:
		writeError(w, 400, "preferred_language_invalid")
		return
	}
	var v profileView
	name, err := s.fields.seal(p.TenantID, p.UserID, "display_name", in.DisplayName)
	if err != nil {
		writeError(w, 503, "protected_field_unavailable")
		return
	}
	err = tx.QueryRow(r.Context(), `INSERT INTO veteran.profiles(user_id,tenant_id,display_name,preferred_language)
 VALUES($1::uuid,$2::uuid,$3,$4)
 ON CONFLICT(user_id) DO UPDATE SET display_name=EXCLUDED.display_name,preferred_language=EXCLUDED.preferred_language
 RETURNING id::text,display_name,preferred_language,created_at`, p.UserID, p.TenantID, name, in.PreferredLanguage).Scan(&v.ID, &v.DisplayName, &v.PreferredLanguage, &v.CreatedAt)
	if err != nil {
		writeError(w, 403, "profile_write_denied")
		return
	}
	v.DisplayName, err = s.fields.open(p.TenantID, p.UserID, "display_name", v.DisplayName)
	if err != nil {
		writeError(w, 503, "protected_field_unavailable")
		return
	}
	if err = s.audit(r.Context(), tx, p, "update", "veteran_profile", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, v)
}

func (s *Server) listCases(w http.ResponseWriter, r *http.Request) {
	p := getP(r)
	tx := getTx(r)
	if e := s.ensureUser(r.Context(), tx, p.Subject); e != nil {
		writeError(w, 500, "user_initialization_failed")
		return
	}
	rows, e := tx.Query(r.Context(), `SELECT `+columns+`, EXISTS(SELECT 1 FROM authz.case_assignments ca WHERE ca.case_id=support_cases.id AND ca.user_id=authz.current_user_id() AND ca.tenant_id=authz.current_tenant_id() AND ca.active=true) FROM support_cases ORDER BY updated_at DESC LIMIT 500`)
	if e != nil {
		writeError(w, 500, "case_query_failed")
		return
	}
	defer rows.Close()
	items := []caseItem{}
	for rows.Next() {
		var v caseItem
		if e := rows.Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID, &v.Priority, &v.DueAt, &v.FollowUp, &v.Outcome, &v.ResultNote, &v.Alternative, &v.AssignedViaCase); e != nil {
			writeError(w, 500, "case_scan_failed")
			return
		}
		resource := authz.Resource{Type: "support_case", ID: v.ID, TenantID: v.TenantID, Sensitivity: "standard", Attributes: map[string]string{"category": v.Category}}
		if v.CreatedBy == p.Subject {
			resource.OwnerID = p.UserID
		}
		if v.AssignedTo != nil && *v.AssignedTo == p.Subject {
			resource.AssignedUserID = p.UserID
		}
		if v.AssignedViaCase {
			resource.AssignedUserID = p.UserID
		}
		if !s.authorize(p, "read", resource, "case_management", false) {
			writeError(w, 403, "abac_denied")
			return
		}
		if s.fields.reveal(&v) != nil {
			writeError(w, 503, "protected_field_unavailable")
			return
		}
		items = append(items, v)
	}
	if e = rows.Err(); e != nil {
		writeError(w, 500, "case_query_failed")
		return
	}
	if e = s.audit(r.Context(), tx, p, "list", "support_case", "", p.RequestID); e != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items})
}
func (s *Server) createCase(w http.ResponseWriter, r *http.Request) {
	p := getP(r)
	tx := getTx(r)
	if e := s.ensureUser(r.Context(), tx, p.Subject); e != nil {
		writeError(w, 500, "user_initialization_failed")
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, 16<<10)
	var in caseInput
	d := json.NewDecoder(r.Body)
	d.DisallowUnknownFields()
	if e := d.Decode(&in); e != nil {
		writeError(w, 400, "invalid_json")
		return
	}
	if d.Decode(&struct{}{}) != io.EOF || (in.Title != "" && in.Summary != "") {
		writeError(w, 400, "invalid_json")
		return
	}
	if in.Contact == "" {
		in.Contact = "IN_APP"
	}
	if in.Title == "" {
		in.Title = in.Summary
	}
	if in.Category == "SOCIAL_SUPPORT" {
		in.Category = "social"
	}
	key := strings.TrimSpace(r.Header.Get("Idempotency-Key"))
	if key == "" || len(key) > 128 || len(r.Header.Values("Idempotency-Key")) != 1 {
		writeError(w, 400, "idempotency_key_required")
		return
	}
	in.Summary = ""
	in.Title = strings.TrimSpace(in.Title)
	in.Description = strings.TrimSpace(in.Description)
	in.Category = strings.TrimSpace(in.Category)
	if in.Contact != "IN_APP" || utf8.RuneCountInString(in.Title) < 3 || utf8.RuneCountInString(in.Title) > 180 || utf8.RuneCountInString(in.Description) > 5000 || !validCategory(in.Category) {
		writeError(w, 400, "validation_failed")
		return
	}
	id := uuid.New()
	if !hasRole(p.Roles, "veteran") || !s.authorize(p, "create", authz.Resource{Type: "support_case", TenantID: p.TenantID, OwnerID: p.UserID, Sensitivity: "standard"}, "case_management", false) {
		writeError(w, 403, "abac_denied")
		return
	}
	var v caseItem
	payload, _ := json.Marshal(in)
	digest := s.fields.digest(p.TenantID, p.Subject, key, payload)
	if s.fields != nil {
		key = hex.EncodeToString(s.fields.digest(p.TenantID, p.Subject, key, nil))
	}
	title, e1 := s.fields.seal(p.TenantID, id.String(), "title", in.Title)
	description, e2 := s.fields.seal(p.TenantID, id.String(), "description", in.Description)
	if e1 != nil || e2 != nil {
		writeError(w, 503, "protected_field_unavailable")
		return
	}
	err := tx.QueryRow(r.Context(), `INSERT INTO support_cases(id,title,description,category,created_by,tenant_id,request_key,request_hash,preferred_contact)
 VALUES($1,$2,$3,$4,$5,$6::uuid,$7,$8,$9)
 ON CONFLICT(tenant_id,created_by,request_key) DO NOTHING RETURNING `+columns, id, title, description, in.Category, p.Subject, p.TenantID, key, digest[:], in.Contact).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID, &v.Priority, &v.DueAt, &v.FollowUp, &v.Outcome, &v.ResultNote, &v.Alternative)
	status, action := 201, "create"
	if errors.Is(err, pgx.ErrNoRows) {
		var same bool
		err = tx.QueryRow(r.Context(), `SELECT `+columns+`,request_hash=$4 FROM support_cases WHERE tenant_id=$1 AND created_by=$2 AND request_key=$3`, p.TenantID, p.Subject, key, digest[:]).Scan(&v.ID, &v.Title, &v.Description, &v.Category, &v.Status, &v.CreatedBy, &v.AssignedTo, &v.CreatedAt, &v.UpdatedAt, &v.TenantID, &v.Priority, &v.DueAt, &v.FollowUp, &v.Outcome, &v.ResultNote, &v.Alternative, &same)
		if err == nil && !same {
			writeError(w, 409, "idempotency_key_conflict")
			return
		}
		status, action = 200, "replay"
	}
	if err != nil {
		writeError(w, 500, "case_create_failed")
		return
	}
	if s.fields.reveal(&v) != nil {
		writeError(w, 503, "protected_field_unavailable")
		return
	}
	if err = s.audit(r.Context(), tx, p, action, "support_case", v.ID, p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, status, struct {
		caseItem
		CaseID string `json:"case_id"`
	}{v, v.ID})
}
func (s *Server) navigation(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "service_directory", TenantID: p.TenantID, Sensitivity: "standard"}, "social_support", false) {
		writeError(w, 403, "forbidden")
		return
	}
	var in struct {
		Type string `json:"service_type"`
		Term string `json:"name"`
	}
	if r.Method == "POST" {
		if !strictBody(w, r, &in) {
			return
		}
		if !utf8.ValidString(in.Term) || utf8.RuneCountInString(in.Term) > 80 || strings.ContainsAny(in.Term, "\x00\r\n") {
			writeError(w, 400, "invalid_search")
			return
		}
	} else {
		in.Type = r.URL.Query().Get("service_type")
	}
	serviceType, err := ai.NormalizeServiceType(in.Type)
	if err != nil {
		writeError(w, 400, "unsupported_service_type")
		return
	}
	items, err := ai.Search(r.Context(), tx, serviceType, in.Term)
	if err != nil {
		writeError(w, 500, "service_directory_unavailable")
		return
	}
	if err = s.audit(r.Context(), tx, p, "navigate", "verified_service_directory", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "mode": "deterministic_verified_directory", "note": "Directory navigation only; no eligibility, diagnosis, referral or treatment decision is made."})
}

func (s *Server) analyticsSummary(w http.ResponseWriter, r *http.Request) {
	p, tx := getP(r), getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "analytics_summary", TenantID: p.TenantID, Sensitivity: "standard"}, "administration", p.MFA) {
		writeError(w, 403, "forbidden")
		return
	}
	rows, err := tx.Query(r.Context(), `SELECT metric_date::text,metric_code,dimension,metric_value,cohort_size
 FROM analytics.tenant_aggregate_metrics
 WHERE tenant_id=authz.current_tenant_id() AND metric_date BETWEEN (now() AT TIME ZONE 'UTC')::date-29 AND (now() AT TIME ZONE 'UTC')::date
 AND cohort_size>=5 AND metric_code IN ('support_case_count','open_case_mean_hours')
 ORDER BY metric_date DESC,metric_code,dimension`)
	if err != nil {
		writeError(w, 500, "analytics_query_failed")
		return
	}
	defer rows.Close()
	type metric struct {
		Date       string         `json:"date"`
		Code       string         `json:"code"`
		Dimension  map[string]any `json:"dimension"`
		Value      int64          `json:"value"`
		CohortSize int            `json:"cohort_size"`
	}
	items := []metric{}
	for rows.Next() {
		var v metric
		if err := rows.Scan(&v.Date, &v.Code, &v.Dimension, &v.Value, &v.CohortSize); err != nil {
			writeError(w, 500, "analytics_scan_failed")
			return
		}
		items = append(items, v)
	}
	if err := rows.Err(); err != nil {
		writeError(w, 500, "analytics_query_failed")
		return
	}
	if err := s.audit(r.Context(), tx, p, "read", "analytics_summary", "", p.RequestID); err != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": items, "privacy_threshold": 5})
}

func (s *Server) connectorStatus(w http.ResponseWriter, r *http.Request) {
	p := getP(r)
	tx := getTx(r)
	if !s.authorize(p, "read", authz.Resource{Type: "connector_status", TenantID: p.TenantID, Sensitivity: "standard"}, "administration", p.MFA) {
		writeError(w, 403, "forbidden")
		return
	}
	if e := s.audit(r.Context(), tx, p, "read", "connector_status", "", p.RequestID); e != nil {
		writeError(w, 500, "audit_write_failed")
		return
	}
	writeJSON(w, 200, map[string]any{"items": s.connectors.Status(), "note": "Configuration only; provider access is not verified."})
}
func (s *Server) authorize(p requestPrincipal, action string, r authz.Resource, purpose string, stepUp bool) bool {
	d := authz.Evaluate(authz.Subject{ID: p.UserID, TenantID: p.TenantID, Roles: p.Roles}, action, r, authz.RequestContext{Purpose: purpose, StepUpAuthenticated: stepUp})
	return d.Allow
}
func hasRole(roles []string, wanted ...string) bool {
	for _, r := range roles {
		for _, w := range wanted {
			if r == w {
				return true
			}
		}
	}
	return false
}
func validCategory(v string) bool {
	switch v {
	case "social", "legal", "employment", "recovery", "navigation", "other":
		return true
	}
	return false
}
func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
func writeError(w http.ResponseWriter, status int, code string) {
	writeJSON(w, status, map[string]string{"error": code})
}
