package httpapi

import "testing"

func TestLegalMatterTransitions(t *testing.T) {
	if !validVeteranLegalTransition("submitted", "withdrawn") {
		t.Fatal("veteran must be able to withdraw submitted matter")
	}
	if !validVeteranLegalTransition("awaiting_information", "withdrawn") {
		t.Fatal("veteran must be able to withdraw while awaiting information")
	}
	for _, p := range [][2]string{{"under_review", "withdrawn"}, {"resolved", "withdrawn"}, {"withdrawn", "withdrawn"}} {
		if validVeteranLegalTransition(p[0], p[1]) {
			t.Fatalf("unexpected veteran transition %s -> %s", p[0], p[1])
		}
	}
	for _, p := range [][2]string{{"submitted", "under_review"}, {"submitted", "awaiting_information"}, {"under_review", "awaiting_information"}, {"under_review", "resolved"}, {"under_review", "closed"}, {"awaiting_information", "under_review"}, {"awaiting_information", "resolved"}, {"awaiting_information", "closed"}} {
		if !validAdvisorLegalTransition(p[0], p[1]) {
			t.Fatalf("expected advisor transition %s -> %s", p[0], p[1])
		}
	}
	for _, p := range [][2]string{{"resolved", "under_review"}, {"closed", "resolved"}, {"withdrawn", "under_review"}, {"submitted", "resolved"}, {"submitted", "closed"}} {
		if validAdvisorLegalTransition(p[0], p[1]) {
			t.Fatalf("unexpected advisor transition %s -> %s", p[0], p[1])
		}
	}
}

func TestLegalMatterCodeDoesNotExposeLegacyFreeText(t *testing.T) {
	if got := legalCodeFromStored("matter_code:benefits_appeal"); got != "benefits_appeal" {
		t.Fatalf("unexpected code: %s", got)
	}
	if got := legalCodeFromStored("a legacy free-text legal summary"); got != "other" {
		t.Fatalf("legacy summary should be redacted, got %s", got)
	}
}
