package authz

import "testing"

func TestVerifiedContextRejectsUntrustedOrIncompleteValues(t *testing.T) {
	cases:=[]VerifiedContext{
		{},
		{SubjectID:"not-a-uuid",TenantID:"00000000-0000-4000-8000-000000000001",Purpose:"self_access",RequestID:"r1",ExternalSubject:"idp-user"},
		{SubjectID:"00000000-0000-4000-8000-000000000001",TenantID:"bad",Purpose:"self_access",RequestID:"r1",ExternalSubject:"idp-user"},
		{SubjectID:"00000000-0000-4000-8000-000000000001",TenantID:"00000000-0000-4000-8000-000000000002",Purpose:"arbitrary",RequestID:"r1",ExternalSubject:"idp-user"},
	}
	for i,c:=range cases { if c.Validate()==nil { t.Fatalf("case %d unexpectedly valid",i) } }
}

func TestVerifiedContextAcceptsKnownPurpose(t *testing.T) {
	c:=VerifiedContext{SubjectID:"00000000-0000-4000-8000-000000000001",TenantID:"00000000-0000-4000-8000-000000000002",Purpose:"case_management",RequestID:"req-123",ExternalSubject:"idp-user"}
	if err:=c.Validate(); err!=nil { t.Fatalf("expected valid context: %v",err) }
}
