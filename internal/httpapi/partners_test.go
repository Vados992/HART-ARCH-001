package httpapi

import "testing"

func TestPartnerReferralServiceTypesExcludeClinicalAndRehabilitation(t *testing.T) {
	for _, code := range []string{"social", "legal", "employment", "education", "housing", "benefits"} {
		if !partnerReferralServiceTypes[code] {
			t.Fatalf("expected %s to be an allowed partner referral type", code)
		}
	}
	for _, code := range []string{"medical", "psychological", "rehabilitation", "unknown", ""} {
		if partnerReferralServiceTypes[code] {
			t.Fatalf("service type %q must not be allowed for self-service partner referral", code)
		}
	}
}
