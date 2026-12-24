package authz

import "testing"

func TestEvaluateTenantIsolation(t *testing.T) {
	s := Subject{ID: "u1", TenantID: "t1", Roles: []string{"coordinator"}}
	r := Resource{Type: "case", TenantID: "t2", AssignedUserID: "u1", Sensitivity: "standard"}
	if got := Evaluate(s, "read", r, RequestContext{}); got.Allow || got.Reason != "tenant_boundary_violation" {
		t.Fatalf("unexpected decision: %+v", got)
	}
}

func TestClinicalRequiresPurposeAssignmentAndStepUp(t *testing.T) {
	s := Subject{ID: "clin1", TenantID: "t1", Roles: []string{"clinician"}}
	r := Resource{Type: "clinical_record", TenantID: "t1", AssignedUserID: "clin1", Sensitivity: "clinical"}
	c := RequestContext{Purpose: "care_delivery", TreatmentRelationship: true, StepUpAuthenticated: true}
	if got := Evaluate(s, "read", r, c); !got.Allow {
		t.Fatalf("expected assigned clinician access: %+v", got)
	}
	c.Purpose = "general_browsing"
	if got := Evaluate(s, "read", r, c); got.Allow {
		t.Fatalf("unexpected access: %+v", got)
	}
	c.Purpose = "care_delivery"
	c.TreatmentRelationship = false
	if got := Evaluate(s, "read", r, c); got.Allow {
		t.Fatalf("unexpected access without treatment relationship: %+v", got)
	}
	c.TreatmentRelationship = true
	c.StepUpAuthenticated = false
	if got := Evaluate(s, "read", r, c); got.Allow {
		t.Fatalf("unexpected access without step-up: %+v", got)
	}
}

func TestPsychologicalDataSeparatedFromClinicalRole(t *testing.T) {
	s := Subject{ID: "clin1", TenantID: "t1", Roles: []string{"clinician"}}
	r := Resource{Type: "psychological_record", TenantID: "t1", AssignedUserID: "clin1", Sensitivity: "psychological"}
	c := RequestContext{Purpose: "psychological_support", StepUpAuthenticated: true}
	if got := Evaluate(s, "read", r, c); got.Allow {
		t.Fatalf("clinician must not inherit psychologist access: %+v", got)
	}
}

func TestVeteranSelfAccessIsReadOnlyForSensitiveRecords(t *testing.T) {
	s := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	r := Resource{Type: "clinical_record", TenantID: "t1", OwnerID: "v1", Sensitivity: "clinical"}
	if got := Evaluate(s, "read", r, RequestContext{Purpose: "self_access"}); !got.Allow {
		t.Fatalf("expected self read: %+v", got)
	}
	if got := Evaluate(s, "update", r, RequestContext{Purpose: "self_access"}); got.Allow {
		t.Fatalf("veteran must not modify clinical record: %+v", got)
	}
}

func TestDefaultDenyAndAdminCannotReadSensitiveData(t *testing.T) {
	s := Subject{ID: "a1", TenantID: "t1", Roles: []string{"admin"}}
	r := Resource{Type: "clinical_record", TenantID: "t1", Sensitivity: "clinical"}
	if got := Evaluate(s, "read", r, RequestContext{Purpose: "care_delivery"}); got.Allow {
		t.Fatalf("admin must not get blanket clinical access: %+v", got)
	}
	r = Resource{Type: "case", TenantID: "t1", Sensitivity: "standard"}
	if got := Evaluate(s, "delete", r, RequestContext{}); got.Allow {
		t.Fatalf("unlisted action must be denied: %+v", got)
	}
}

func TestVerifiedServiceDirectoryRequiresApprovedRoleAndTenant(t *testing.T) {
	r := Resource{Type: "service_directory", TenantID: "t1", Sensitivity: "standard"}
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	if got := Evaluate(veteran, "read", r, RequestContext{Purpose: "social_support"}); !got.Allow {
		t.Fatalf("veteran should read verified service directory: %+v", got)
	}
	outsider := Subject{ID: "u2", TenantID: "t1", Roles: []string{"employer_partner"}}
	if got := Evaluate(outsider, "read", r, RequestContext{Purpose: "social_support"}); !got.Allow {
		t.Fatalf("approved partner role should read directory: %+v", got)
	}
	outsider.Roles = []string{"unknown"}
	if got := Evaluate(outsider, "read", r, RequestContext{}); got.Allow {
		t.Fatalf("unrecognized role must be denied: %+v", got)
	}
	outsider.TenantID = "t2"
	if got := Evaluate(outsider, "read", r, RequestContext{}); got.Allow {
		t.Fatalf("cross-tenant directory access must be denied: %+v", got)
	}
	if got := Evaluate(veteran, "update", r, RequestContext{}); got.Allow {
		t.Fatalf("directory must remain read-only to API users: %+v", got)
	}
}

func TestEmploymentOpportunityDirectoryRequiresApprovedRoleAndPurpose(t *testing.T) {
	r := Resource{Type: "employment_opportunity", TenantID: "t1", Sensitivity: "standard"}
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	if got := Evaluate(veteran, "read", r, RequestContext{Purpose: "employment_support"}); !got.Allow {
		t.Fatalf("veteran should read employment opportunities: %+v", got)
	}
	if got := Evaluate(veteran, "read", r, RequestContext{Purpose: "social_support"}); got.Allow {
		t.Fatalf("wrong purpose must be denied: %+v", got)
	}
	unknown := Subject{ID: "u1", TenantID: "t1", Roles: []string{"unknown"}}
	if got := Evaluate(unknown, "read", r, RequestContext{Purpose: "employment_support"}); got.Allow {
		t.Fatalf("unapproved role must be denied: %+v", got)
	}
}

func TestLegalMattersRequireOwnerOrAssignedLegalAdvisor(t *testing.T) {
	r := Resource{Type: "legal_matter", TenantID: "t1", Sensitivity: "standard"}
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	if got := Evaluate(veteran, "create", Resource{Type: "legal_matter", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}, RequestContext{Purpose: "legal_assistance"}); !got.Allow {
		t.Fatalf("veteran should create own matter: %+v", got)
	}
	if got := Evaluate(veteran, "read", Resource{Type: "legal_matter", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}, RequestContext{Purpose: "self_access"}); got.Allow {
		t.Fatalf("legal matter must require legal_assistance purpose: %+v", got)
	}
	advisor := Subject{ID: "l1", TenantID: "t1", Roles: []string{"legal_advisor"}}
	assigned := r
	assigned.AssignedUserID = "l1"
	if got := Evaluate(advisor, "read", assigned, RequestContext{Purpose: "legal_assistance"}); !got.Allow {
		t.Fatalf("assigned legal advisor should read matter: %+v", got)
	}
	if got := Evaluate(advisor, "update", assigned, RequestContext{Purpose: "legal_assistance"}); !got.Allow {
		t.Fatalf("assigned legal advisor should update matter: %+v", got)
	}
	if got := Evaluate(advisor, "read", r, RequestContext{Purpose: "legal_assistance"}); got.Allow {
		t.Fatalf("unassigned legal advisor must be denied: %+v", got)
	}
	admin := Subject{ID: "a1", TenantID: "t1", Roles: []string{"admin"}}
	if got := Evaluate(admin, "read", r, RequestContext{Purpose: "legal_assistance"}); got.Allow {
		t.Fatalf("tenant admin must not receive blanket legal matter access: %+v", got)
	}
}

func TestPartnerReferralsAreVeteranSelfServiceOnly(t *testing.T) {
	r := Resource{Type: "partner_referral", TenantID: "t1", Sensitivity: "standard"}
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	if got := Evaluate(veteran, "create", Resource{Type: "partner_referral", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}, RequestContext{Purpose: "social_support"}); !got.Allow {
		t.Fatalf("veteran should create own referral: %+v", got)
	}
	if got := Evaluate(veteran, "read", Resource{Type: "partner_referral", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}, RequestContext{Purpose: "self_access"}); got.Allow {
		t.Fatalf("referral must require social support purpose: %+v", got)
	}
	admin := Subject{ID: "admin", TenantID: "t1", Roles: []string{"admin"}}
	if got := Evaluate(admin, "read", r, RequestContext{Purpose: "social_support"}); got.Allow {
		t.Fatalf("admin must not receive blanket referral access: %+v", got)
	}
	staff := Subject{ID: "staff", TenantID: "t1", Roles: []string{"social_worker"}}
	if got := Evaluate(staff, "read", Resource{Type: "partner_referral", TenantID: "t1", AssignedUserID: "staff", Sensitivity: "standard"}, RequestContext{Purpose: "social_support"}); got.Allow {
		t.Fatalf("staff must not read veteran-owned referrals through self-service policy: %+v", got)
	}
}

func TestAssignedCaseStaffAreLimitedToTheirServiceCategory(t *testing.T) {
	cases := []struct {
		role, category string
		allow          bool
	}{
		{"social_worker", "social", true}, {"social_worker", "navigation", true}, {"social_worker", "legal", false},
		{"legal_advisor", "legal", true}, {"legal_advisor", "social", false},
		{"employer_partner", "employment", true}, {"employer_partner", "social", false},
	}
	for _, tc := range cases {
		subject := Subject{ID: "staff", TenantID: "t1", Roles: []string{tc.role}}
		resource := Resource{Type: "support_case", TenantID: "t1", AssignedUserID: "staff", Sensitivity: "standard", Attributes: map[string]string{"category": tc.category}}
		got := Evaluate(subject, "read", resource, RequestContext{Purpose: "case_management"})
		if got.Allow != tc.allow {
			t.Fatalf("role=%s category=%s expected allow=%v, got %+v", tc.role, tc.category, tc.allow, got)
		}
	}
}

func TestSocialApplicationsRequireOwnerOrAssignedSocialWorkerPurpose(t *testing.T) {
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	own := Resource{Type: "social_application", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}
	if got := Evaluate(veteran, "read", own, RequestContext{Purpose: "self_access"}); !got.Allow {
		t.Fatalf("veteran should read own application: %+v", got)
	}
	if got := Evaluate(veteran, "update", own, RequestContext{Purpose: "social_support"}); got.Allow {
		t.Fatalf("veteran self-service must use self_access purpose: %+v", got)
	}
	worker := Subject{ID: "sw1", TenantID: "t1", Roles: []string{"social_worker"}}
	assigned := Resource{Type: "social_application", TenantID: "t1", AssignedUserID: "sw1", Sensitivity: "standard"}
	if got := Evaluate(worker, "read", assigned, RequestContext{Purpose: "social_support"}); !got.Allow {
		t.Fatalf("assigned social worker should read queue item: %+v", got)
	}
	if got := Evaluate(worker, "update", assigned, RequestContext{Purpose: "social_support"}); !got.Allow {
		t.Fatalf("assigned social worker should review queue item: %+v", got)
	}
	if got := Evaluate(worker, "update", assigned, RequestContext{Purpose: "self_access"}); got.Allow {
		t.Fatalf("worker must not review through self-access purpose: %+v", got)
	}
	admin := Subject{ID: "a1", TenantID: "t1", Roles: []string{"admin"}}
	if got := Evaluate(admin, "read", Resource{Type: "social_application", TenantID: "t1", Sensitivity: "standard"}, RequestContext{Purpose: "social_support"}); got.Allow {
		t.Fatalf("admin must not receive blanket social application access: %+v", got)
	}
}

func TestEmploymentApplicationsAreVeteranOwnedAndPurposeBound(t *testing.T) {
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	own := Resource{Type: "employment_application", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}
	if got := Evaluate(veteran, "create", own, RequestContext{Purpose: "employment_support"}); !got.Allow {
		t.Fatalf("veteran should create own employment application: %+v", got)
	}
	if got := Evaluate(veteran, "read", own, RequestContext{Purpose: "self_access"}); got.Allow {
		t.Fatalf("employment application requires employment_support purpose: %+v", got)
	}
	admin := Subject{ID: "admin", TenantID: "t1", Roles: []string{"admin"}}
	if got := Evaluate(admin, "read", Resource{Type: "employment_application", TenantID: "t1", Sensitivity: "standard"}, RequestContext{Purpose: "employment_support"}); got.Allow {
		t.Fatalf("admin must not receive blanket employment application access: %+v", got)
	}
}

func TestRecoveryPlansRequireOwnerOrAssignedCoordinatorPurpose(t *testing.T) {
	veteran := Subject{ID: "v1", TenantID: "t1", Roles: []string{"veteran"}}
	own := Resource{Type: "recovery_plan", TenantID: "t1", OwnerID: "v1", Sensitivity: "standard"}
	if got := Evaluate(veteran, "read", own, RequestContext{Purpose: "self_access"}); !got.Allow {
		t.Fatalf("veteran should read own recovery plan: %+v", got)
	}
	if got := Evaluate(veteran, "update", own, RequestContext{Purpose: "case_management"}); got.Allow {
		t.Fatalf("veteran self-service must use self_access: %+v", got)
	}
	coordinator := Subject{ID: "c1", TenantID: "t1", Roles: []string{"coordinator"}}
	assigned := Resource{Type: "recovery_plan", TenantID: "t1", AssignedUserID: "c1", Sensitivity: "standard"}
	if got := Evaluate(coordinator, "read", assigned, RequestContext{Purpose: "case_management"}); !got.Allow {
		t.Fatalf("assigned coordinator should read recovery queue: %+v", got)
	}
	if got := Evaluate(coordinator, "update", assigned, RequestContext{Purpose: "case_management"}); !got.Allow {
		t.Fatalf("assigned coordinator should review recovery plan: %+v", got)
	}
	if got := Evaluate(coordinator, "read", assigned, RequestContext{Purpose: "self_access"}); got.Allow {
		t.Fatalf("coordinator must not access through self_access: %+v", got)
	}
	admin := Subject{ID: "a1", TenantID: "t1", Roles: []string{"admin"}}
	if got := Evaluate(admin, "read", Resource{Type: "recovery_plan", TenantID: "t1", Sensitivity: "standard"}, RequestContext{Purpose: "case_management"}); got.Allow {
		t.Fatalf("admin must not receive blanket recovery plan access: %+v", got)
	}
}

func TestDenyUnknownAndWrongPurpose(t *testing.T) {
	for _, role := range []string{"veteran", "admin", "auditor", "clinician", "psychologist", "coordinator", "social_worker", "legal_advisor", "employer_partner", "registration_operator"} {
		s := Subject{ID: "u", TenantID: "t", Roles: []string{role}}
		for _, kind := range []string{"unknown", "support_case", "clinical_record", "psychological_record", "service_directory", "visit", "employment_opportunity", "connector_status", "veteran_profile"} {
			r := Resource{Type: kind, OwnerID: "u", AssignedUserID: "u", TenantID: "t", Sensitivity: "standard"}
			for _, action := range []string{"read", "create", "update", "delete"} {
				if Evaluate(s, action, r, RequestContext{Purpose: "wrong", StepUpAuthenticated: true}).Allow {
					t.Fatalf("unexpected %s %s %s", role, action, kind)
				}
			}
		}
	}
}
