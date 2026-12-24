package authz

import "strings"

type Subject struct {
	ID         string
	TenantID   string
	Roles      []string
	Attributes map[string]string
}

type Resource struct {
	Type           string
	ID             string
	TenantID       string
	OwnerID        string
	AssignedUserID string
	Sensitivity    string
	Attributes     map[string]string
}

type RequestContext struct {
	Purpose               string
	RequestID             string
	StepUpAuthenticated   bool
	TreatmentRelationship bool
}

type Decision struct {
	Allow  bool
	Reason string
}

func Evaluate(s Subject, action string, r Resource, c RequestContext) Decision {
	deny := func(reason string) Decision { return Decision{Allow: false, Reason: reason} }
	allow := func(reason string) Decision { return Decision{Allow: true, Reason: reason} }

	if strings.TrimSpace(s.ID) == "" || strings.TrimSpace(s.TenantID) == "" {
		return deny("missing_verified_subject_or_tenant")
	}
	if strings.TrimSpace(r.TenantID) == "" || r.TenantID != s.TenantID {
		return deny("tenant_boundary_violation")
	}
	if strings.TrimSpace(action) == "" || strings.TrimSpace(r.Type) == "" {
		return deny("incomplete_authorization_request")
	}

	self := r.OwnerID != "" && r.OwnerID == s.ID
	assigned := r.AssignedUserID != "" && r.AssignedUserID == s.ID
	has := func(role string) bool {
		for _, v := range s.Roles {
			if v == role {
				return true
			}
		}
		return false
	}
	if r.Type == "connector_status" && has("registration_operator") && c.StepUpAuthenticated && c.Purpose == "administration" && action == "read" {
		return allow("operator_connector_status")
	}
	if r.Type == "registration" {
		if c.Purpose == "administration" && has("registration_operator") && c.StepUpAuthenticated && (action == "read" || action == "decide") {
			return allow("registration_review")
		}
		return deny("registration_operator_mfa_required")
	}
	if r.Type != "identity" {
		self = self && has("veteran")
	}
	// This checks workspace access only. PostgreSQL rechecks the live route per row.
	if r.Type == "visit" {
		if !c.StepUpAuthenticated || (r.Sensitivity != "clinical" && r.Sensitivity != "psychological") {
			return deny("visit_scope_required")
		}
		if self && c.Purpose == "self_access" && (action == "read" || action == "create" || action == "update") {
			return allow("own_visit")
		}
		if (action == "read" || action == "update") && ((r.Sensitivity == "clinical" && has("clinician") && c.Purpose == "care_delivery") || (r.Sensitivity == "psychological" && has("psychologist") && c.Purpose == "psychological_support")) {
			return allow("scoped_specialist_queue")
		}
		return deny("visit_role_denied")
	}
	if (r.Type == "clinical_record" && r.Sensitivity != "clinical") || (r.Type == "psychological_record" && r.Sensitivity != "psychological") {
		return deny("invalid_classification")
	}
	switch r.Sensitivity {
	case "clinical":
		if action == "read" && self && c.Purpose == "self_access" {
			return allow("veteran_self_access")
		}
		if has("clinician") && assigned && c.TreatmentRelationship && c.StepUpAuthenticated && c.Purpose == "care_delivery" && (action == "read" || action == "create" || action == "update") {
			return allow("assigned_clinician_care_delivery")
		}
		return deny("clinical_data_requires_assigned_clinician_and_care_purpose")
	case "psychological":
		if action == "read" && self && c.Purpose == "self_access" {
			return allow("veteran_self_access")
		}
		if has("psychologist") && assigned && c.TreatmentRelationship && c.StepUpAuthenticated && c.Purpose == "psychological_support" && (action == "read" || action == "create" || action == "update") {
			return allow("assigned_psychologist_support")
		}
		return deny("psychological_data_requires_assigned_specialist_and_purpose")
	}
	if r.Sensitivity != "" && r.Sensitivity != "standard" {
		return deny("unknown_sensitivity_class")
	}

	// Legal matters are restricted to the veteran concerned and explicitly assigned
	// legal advisers. Tenant administrators do not receive blanket matter access.
	if r.Type == "recovery_plan" {
		if c.Purpose == "self_access" && self && (action == "read" || action == "create" || action == "update") {
			return allow("veteran_own_recovery_plan")
		}
		if c.Purpose == "case_management" && assigned && has("coordinator") && (action == "read" || action == "update") {
			return allow("assigned_coordinator_recovery_plan")
		}
		return deny("recovery_plan_requires_owner_or_assigned_coordinator_purpose")
	}
	if r.Type == "social_application" {
		if c.Purpose == "self_access" && self && (action == "read" || action == "create" || action == "update") {
			return allow("veteran_own_social_application")
		}
		if c.Purpose == "social_support" && assigned && has("social_worker") && (action == "read" || action == "update") {
			return allow("assigned_social_worker_application")
		}
		return deny("social_application_requires_owner_or_assigned_social_worker_purpose")
	}
	if r.Type == "partner_referral" {
		if c.Purpose != "social_support" {
			return deny("partner_referral_requires_social_support_purpose")
		}
		if self && (action == "read" || action == "create" || action == "update") {
			return allow("veteran_own_partner_referral")
		}
		return deny("partner_referral_is_veteran_self_service_only")
	}
	if r.Type == "support_case" && c.Purpose == "case_management" {
		if action == "assign" && (has("coordinator") || has("admin")) {
			return allow("tenant_case_assignment")
		}
		if (action == "read" || action == "update") && (has("coordinator") || has("admin")) {
			return allow("tenant_case_coordination")
		}
	}
	if r.Type == "legal_matter" && action == "assign" && c.Purpose == "legal_assistance" && (has("coordinator") || has("admin")) {
		return allow("tenant_legal_matter_assignment")
	}
	if r.Type == "legal_matter" {
		if c.Purpose != "legal_assistance" {
			return deny("legal_matter_requires_legal_assistance_purpose")
		}
		if action == "assign" && (has("coordinator") || has("admin")) {
			return allow("coordinator_legal_matter_assignment")
		}
		if self && (action == "read" || action == "create" || action == "update") {
			return allow("veteran_own_legal_matter")
		}
		if assigned && has("legal_advisor") && (action == "read" || action == "update") {
			return allow("assigned_legal_advisor")
		}
		return deny("legal_matter_requires_owner_or_assigned_legal_advisor")
	}

	if r.Type == "analytics_summary" {
		if c.Purpose == "administration" && action == "read" && (has("coordinator") || has("admin") || has("auditor")) {
			return allow("summary_reader")
		}
		return deny("summary_role_required")
	}
	if r.Type == "service_directory" {
		if action == "read" && c.Purpose == "social_support" && (has("veteran") || has("coordinator") || has("social_worker") || has("legal_advisor") || has("employer_partner") || has("admin") || has("auditor")) {
			return allow("tenant_verified_service_directory")
		}
		return deny("directory_read_only")
	}
	if r.Type == "employment_application" {
		if c.Purpose == "employment_support" && self && (action == "read" || action == "create" || action == "update") {
			return allow("veteran_own_employment_application")
		}
		return deny("employment_application_requires_veteran_owner_and_employment_purpose")
	}
	if r.Type == "employment_opportunity" && action == "read" && c.Purpose == "employment_support" && (has("veteran") || has("coordinator") || has("employer_partner") || has("admin") || has("auditor")) {
		return allow("tenant_employment_opportunity_directory")
	}

	if r.Type == "identity" && self && action == "read" && c.Purpose == "self_access" {
		return allow("own_identity")
	}
	if r.Type == "connector_status" && action == "read" && c.Purpose == "administration" && (has("admin") || has("auditor")) {
		return allow("connector_configuration")
	}
	if r.Type == "veteran_profile" && self && c.Purpose == "self_access" && (action == "read" || action == "update") {
		return allow("own_profile")
	}
	if r.Type != "support_case" || c.Purpose != "case_management" {
		return deny("no_matching_abac_policy")
	}
	if self {
		switch action {
		case "read", "create", "update":
			return allow("owner_access")
		}
	}
	if assigned && r.Type == "support_case" && (action == "read" || action == "update") {
		category := r.Attributes["category"]
		if has("social_worker") && (category == "social" || category == "navigation") {
			return allow("assigned_social_support_case")
		}
		if has("legal_advisor") && category == "legal" {
			return allow("assigned_legal_support_case")
		}
		if has("employer_partner") && category == "employment" {
			return allow("assigned_employment_partner_case")
		}
	}
	return deny("no_matching_abac_policy")
}
