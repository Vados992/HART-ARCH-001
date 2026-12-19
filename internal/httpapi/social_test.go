package httpapi

import "testing"

func TestSocialApplicationTransitions(t *testing.T) {
	if !validVeteranSocialTransition("submitted", "withdrawn") {
		t.Fatal("veteran must be able to withdraw a submitted request")
	}
	if !validVeteranSocialTransition("under_review", "withdrawn") {
		t.Fatal("veteran must be able to withdraw a request under review")
	}
	if validVeteranSocialTransition("approved", "withdrawn") {
		t.Fatal("approved request must not be withdrawn through self-service")
	}
	valid := [][2]string{{"submitted", "under_review"}, {"submitted", "awaiting_information"}, {"under_review", "approved"}, {"under_review", "rejected"}, {"awaiting_information", "under_review"}}
	for _, p := range valid {
		if !validSocialWorkerTransition(p[0], p[1]) {
			t.Fatalf("expected staff transition %s -> %s", p[0], p[1])
		}
	}
	invalid := [][2]string{{"submitted", "approved"}, {"approved", "under_review"}, {"rejected", "approved"}, {"withdrawn", "under_review"}}
	for _, p := range invalid {
		if validSocialWorkerTransition(p[0], p[1]) {
			t.Fatalf("unexpected staff transition %s -> %s", p[0], p[1])
		}
	}
}
