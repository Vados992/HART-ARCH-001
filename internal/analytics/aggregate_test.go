package analytics

import (
	"context"
	"testing"

	"github.com/Vados992/HART-ARCH-001/internal/authz"
)

func TestAggregateRequiresDedicatedOperationAction(t *testing.T) {
	verified := authz.VerifiedContext{SubjectID: "00000000-0000-4000-8000-000000000001", TenantID: "00000000-0000-4000-8000-000000000002", ExternalSubject: "analytics-service-test", Purpose: "administration"}
	if _, err := AggregateSupportCases(context.Background(), nil, verified); err == nil {
		t.Fatal("aggregate worker must require the dedicated operation action")
	}
}
