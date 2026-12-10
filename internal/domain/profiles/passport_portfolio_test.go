package profiles

import (
	"errors"
	"testing"
)

func TestPassportPortfolioPolicies(t *testing.T) {
	t.Run("01_subscription_allowances", func(t *testing.T) {
		cases := []struct {
			tier   string
			photos int
			videos int
		}{
			{"free", 5, 1},
			{"standard", 15, 3},
			{"premium", 30, 5},
			{"unknown", 5, 1},
			{"", 5, 1},
		}

		for _, tc := range cases {
			result := ResolvePassportMediaAllowance(tc.tier)

			if result.Photos != tc.photos ||
				result.Videos != tc.videos ||
				result.MaxVideoDurationSeconds != 60 {
				t.Fatalf("Incorrect allowance: %s %+v",
					tc.tier, result)
			}
		}
	})

	t.Run("02_equal_xp_across_subscription_tiers", func(t *testing.T) {
		for _, tier := range []string{
			"free", "standard", "premium",
		} {
			result := ResolvePassportMediaAllowance(tier)

			if result.MaxPortfolioXP != 5 ||
				result.MaxHistoricalXP != 15 {
				t.Fatal("Subscription changed XP entitlement")
			}
		}
	})

	t.Run("03_photo_capacity", func(t *testing.T) {
		allowance := ResolvePassportMediaAllowance("free")

		if err := allowance.CanAdd(
			PassportMediaUsage{Photos: 4},
			PassportMediaUsage{Photos: 1},
		); err != nil {
			t.Fatal(err)
		}

		if err := allowance.CanAdd(
			PassportMediaUsage{Photos: 5},
			PassportMediaUsage{Photos: 1},
		); !errors.Is(err, ErrPassportMediaLimit) {
			t.Fatal("Photo limit bypassed")
		}
	})

	t.Run("04_video_capacity_and_downgrade", func(t *testing.T) {
		allowance := ResolvePassportMediaAllowance("standard")

		if err := allowance.CanAdd(
			PassportMediaUsage{Videos: 2},
			PassportMediaUsage{Videos: 1},
		); err != nil {
			t.Fatal(err)
		}

		if err := allowance.CanAdd(
			PassportMediaUsage{Videos: 5},
			PassportMediaUsage{Videos: 1},
		); !errors.Is(err, ErrPassportMediaLimit) {
			t.Fatal("Downgraded account exceeded video capacity")
		}

		if err := allowance.CanAdd(
			PassportMediaUsage{Videos: 5},
			PassportMediaUsage{Photos: 1},
		); err != nil {
			t.Fatal("Independent photo allowance incorrectly blocked")
		}
	})

	t.Run("05_genuine_project_and_permission", func(t *testing.T) {
		req := PassportPortfolioProjectRequest{
			Title:               "End of tenancy cleaning",
			EvidenceSummary:     "Previous client confirmed the work",
			Classification:      "professional_work",
			PermissionConfirmed: true,
		}

		if err := req.Validate(); err != nil {
			t.Fatal(err)
		}

		req.PermissionConfirmed = false

		if !errors.Is(req.Validate(), ErrPassportPortfolioInvalid) {
			t.Fatal("Missing permission accepted")
		}

		req.PermissionConfirmed = true
		req.EvidenceSummary = ""

		if !errors.Is(req.Validate(), ErrPassportPortfolioInvalid) {
			t.Fatal("Professional work without evidence accepted")
		}
	})

	t.Run("06_video_duration_boundaries", func(t *testing.T) {
		for _, duration := range []int{1, 30, 60} {
			req := PassportPortfolioMediaRequest{
				MediaID:         1,
				Format:          "video",
				DurationSeconds: duration,
				AIUsage:         "none",
			}

			if err := req.Validate("professional_work"); err != nil {
				t.Fatalf("Valid duration rejected: %d", duration)
			}
		}

		for _, duration := range []int{-1, 0, 61, 120} {
			req := PassportPortfolioMediaRequest{
				MediaID:         1,
				Format:          "video",
				DurationSeconds: duration,
				AIUsage:         "none",
			}

			if !errors.Is(
				req.Validate("professional_work"),
				ErrPassportPortfolioInvalid,
			) {
				t.Fatalf("Invalid duration accepted: %d", duration)
			}
		}
	})

	t.Run("07_genuine_media_and_assisted_editing", func(t *testing.T) {
		for _, usage := range []string{
			"none", "assisted_editing",
		} {
			req := PassportPortfolioMediaRequest{
				MediaID: 1,
				Format:  "photo",
				AIUsage: usage,
			}

			if err := req.Validate("professional_work"); err != nil {
				t.Fatal(err)
			}
		}

		req := PassportPortfolioMediaRequest{
			MediaID: 1,
			Format:  "photo",
			AIUsage: "generated",
		}

		if !errors.Is(
			req.Validate("professional_work"),
			ErrPassportPortfolioInvalid,
		) {
			t.Fatal("Generated image accepted as genuine work")
		}
	})

	t.Run("08_ai_showcase_classification", func(t *testing.T) {
		project := PassportPortfolioProjectRequest{
			Title:               "Cleaning business promotion",
			Classification:      "ai_promotion",
			PermissionConfirmed: true,
		}

		if err := project.Validate(); err != nil {
			t.Fatal(err)
		}

		media := PassportPortfolioMediaRequest{
			MediaID:         1,
			Format:          "video",
			DurationSeconds: 30,
			AIUsage:         "generated",
		}

		if err := media.Validate("ai_promotion"); err != nil {
			t.Fatal(err)
		}

		if PassportPortfolioDisplayLabel("ai_promotion") !=
			"AI-generated promotional content" {
			t.Fatal("AI promotional label missing")
		}

		if PassportPortfolioProjectRewardEligible(
			"ai_promotion", "verified", 5,
		) {
			t.Fatal("AI promotion incorrectly eligible for XP")
		}
	})

	t.Run("09_moderation_transitions", func(t *testing.T) {
		review := PassportPortfolioReviewRequest{
			Status: "verified",
			Reason: "Previous work independently confirmed",
		}

		if err := review.Validate(
			"professional_work", "pending",
		); err != nil {
			t.Fatal(err)
		}

		if !errors.Is(
			review.Validate("ai_promotion", "pending"),
			ErrPassportPortfolioInvalid,
		) {
			t.Fatal("AI promotion received professional verification")
		}

		review.Status = "promotional_only"

		if err := review.Validate(
			"ai_promotion", "pending",
		); err != nil {
			t.Fatal(err)
		}

		review.Status = "revoked"

		if err := review.Validate(
			"professional_work", "verified",
		); err != nil {
			t.Fatal(err)
		}

		review.Status = "verified"

		if !errors.Is(
			review.Validate("professional_work", "revoked"),
			ErrPassportPortfolioInvalid,
		) {
			t.Fatal("Revoked evidence restored without new review")
		}
	})

	t.Run("10_project_reward_eligibility", func(t *testing.T) {
		for _, count := range []int{1, 5, 30} {
			if !PassportPortfolioProjectRewardEligible(
				"professional_work", "verified", count,
			) {
				t.Fatal("Verified genuine project rejected")
			}
		}

		for _, status := range []string{
			"pending", "rejected", "revoked", "promotional_only",
		} {
			if PassportPortfolioProjectRewardEligible(
				"professional_work", status, 5,
			) {
				t.Fatal("Unverified project earned XP")
			}
		}

		if PassportPortfolioProjectRewardEligible(
			"professional_work", "verified", 0,
		) {
			t.Fatal("Project without approved media earned XP")
		}
	})
}
