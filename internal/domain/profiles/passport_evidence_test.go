package profiles

import (
	"errors"
	"strings"
	"testing"

	"github.com/lib/pq"
)

func TestPassportEvidenceValidation(t *testing.T) {
	validReference := func() PassportReferenceRequest {
		return PassportReferenceRequest{
			RefereeName:      "Previous Client",
			RefereeEmail:     " CLIENT@EXAMPLE.COM ",
			Organisation:     "Example Business",
			Relationship:     "Previous cleaning client",
			ReferenceSummary: "Confirmed professional cleaning work",
			ConsentConfirmed: true,
		}
	}

	t.Run("01_experience_submission", func(t *testing.T) {
		req := PassportExperienceRequest{
			ClaimedYears:    13,
			EvidenceSummary: "  Previous professional employment  ",
		}

		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}

		if req.EvidenceSummary != "Previous professional employment" {
			t.Fatal("Evidence normalization failed")
		}
	})

	t.Run("02_invalid_experience_claims", func(t *testing.T) {
		for _, years := range []int{-1, 0, 81} {
			req := PassportExperienceRequest{
				ClaimedYears:    years,
				EvidenceSummary: "Employment evidence",
			}

			if !errors.Is(req.Validate(), ErrPassportInvalid) {
				t.Fatalf("Invalid years accepted: %d", years)
			}
		}

		req := PassportExperienceRequest{
			ClaimedYears:    13,
			EvidenceSummary: strings.Repeat("x", 2001),
		}

		if !errors.Is(req.Validate(), ErrPassportInvalid) {
			t.Fatal("Oversized evidence accepted")
		}
	})

	t.Run("03_reference_submission", func(t *testing.T) {
		req := validReference()

		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}

		if req.RefereeEmail != "client@example.com" {
			t.Fatal("Email normalization failed")
		}
	})

	t.Run("04_reference_consent_required", func(t *testing.T) {
		req := validReference()
		req.ConsentConfirmed = false

		if !errors.Is(req.Validate(), ErrPassportInvalid) {
			t.Fatal("Reference without consent accepted")
		}
	})

	t.Run("05_reference_email_and_content", func(t *testing.T) {
		for _, email := range []string{
			"",
			"invalid",
			"Name <client@example.com>",
		} {
			req := validReference()
			req.RefereeEmail = email

			if !errors.Is(req.Validate(), ErrPassportInvalid) {
				t.Fatalf("Invalid email accepted: %q", email)
			}
		}

		req := validReference()
		req.ReferenceSummary = " "

		if !errors.Is(req.Validate(), ErrPassportInvalid) {
			t.Fatal("Empty reference accepted")
		}
	})

	t.Run("06_experience_verification", func(t *testing.T) {
		req := PassportEvidenceReview{
			Status:        "verified",
			VerifiedYears: 13,
			Reason:        "Employment history independently confirmed",
		}

		if err := req.Validate("experience", 15, "pending"); err != nil {
			t.Fatal(err)
		}

		req.VerifiedYears = 16

		if !errors.Is(
			req.Validate("experience", 15, "pending"),
			ErrPassportInvalid,
		) {
			t.Fatal("Verified years exceeded claimed years")
		}
	})

	t.Run("07_reference_verification", func(t *testing.T) {
		req := PassportEvidenceReview{
			Status:     "verified",
			IsPositive: true,
			Reason:     "Reference independently confirmed",
		}

		if err := req.Validate("reference", 0, "pending"); err != nil {
			t.Fatal(err)
		}

		req.VerifiedYears = 5

		if !errors.Is(
			req.Validate("reference", 0, "pending"),
			ErrPassportInvalid,
		) {
			t.Fatal("Reference incorrectly accepted experience years")
		}
	})

	t.Run("08_rejection_and_revocation", func(t *testing.T) {
		reject := PassportEvidenceReview{
			Status: "rejected",
			Reason: "Evidence could not be authenticated",
		}

		revoke := PassportEvidenceReview{
			Status: "revoked",
			Reason: "Evidence subsequently found fraudulent",
		}

		for _, kind := range []string{"experience", "reference"} {
			if err := reject.Validate(kind, 15, "pending"); err != nil {
				t.Fatal(err)
			}

			if err := revoke.Validate(kind, 15, "verified"); err != nil {
				t.Fatal(err)
			}
		}

		reject.IsPositive = true

		if !errors.Is(
			reject.Validate("reference", 0, "pending"),
			ErrPassportInvalid,
		) {
			t.Fatal("Rejected reference retained positive status")
		}
	})

	t.Run("09_invalid_review_transitions", func(t *testing.T) {
		cases := []struct {
			from string
			to   string
		}{
			{"verified", "verified"},
			{"revoked", "verified"},
			{"rejected", "verified"},
			{"pending", "revoked"},
			{"pending", "pending"},
			{"verified", "rejected"},
		}

		for _, tc := range cases {
			req := PassportEvidenceReview{
				Status: tc.to,
				Reason: "Review reason",
			}

			if !errors.Is(
				req.Validate("reference", 0, tc.from),
				ErrPassportInvalid,
			) {
				t.Fatalf("Invalid transition accepted: %+v", tc)
			}
		}

		req := PassportEvidenceReview{Status: "verified"}

		if !errors.Is(
			req.Validate("reference", 0, "pending"),
			ErrPassportInvalid,
		) {
			t.Fatal("Review without reason accepted")
		}
	})

	t.Run("10_duplicate_evidence_error_mapping", func(t *testing.T) {
		for _, constraint := range []string{
			"passport_experience_active_unique",
			"passport_reference_active_unique",
		} {
			err := &pq.Error{
				Code:       "23505",
				Constraint: constraint,
			}

			if !errors.Is(
				passportEvidenceError(err),
				ErrPassportEvidenceConflict,
			) {
				t.Fatal("Duplicate evidence error not mapped")
			}
		}

		unrelated := &pq.Error{
			Code:       "23505",
			Constraint: "unrelated_unique_constraint",
		}

		if passportEvidenceError(unrelated) != unrelated {
			t.Fatal("Unrelated database error incorrectly mapped")
		}
	})
}
