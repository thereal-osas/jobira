package profiles

import "testing"

func TestPassportHistoricalRewards(t *testing.T) {
	t.Run("01_experience_boundaries", func(t *testing.T) {
		cases := []struct {
			years int
			xp    int
			badge string
		}{
			{-1, 0, ""},
			{0, 0, ""},
			{1, 1, "Established Cleaner"},
			{2, 1, "Established Cleaner"},
			{3, 2, "Experienced Cleaner"},
			{5, 2, "Experienced Cleaner"},
			{6, 3, "Experienced Professional"},
			{9, 3, "Experienced Professional"},
			{10, 4, "Senior Professional"},
			{13, 4, "Senior Professional"},
			{15, 4, "Senior Professional"},
			{16, 5, "Highly Experienced Professional"},
			{21, 5, "Highly Experienced Professional"},
			{40, 5, "Highly Experienced Professional"},
		}

		for _, tc := range cases {
			result := ResolvePassportExperience(tc.years)

			if result.XP != tc.xp ||
				result.Badge != tc.badge {
				t.Fatalf(
					"Incorrect experience award for %d years: %+v",
					tc.years, result,
				)
			}
		}
	})

	t.Run("02_reference_cap", func(t *testing.T) {
		result := ResolvePassportHistoricalRewards(0, 20, 0, 0)

		if result.ReferencesXP != 5 ||
			result.TotalXP != 5 {
			t.Fatal("Reference cap failed")
		}
	})

	t.Run("03_portfolio_cap", func(t *testing.T) {
		result := ResolvePassportHistoricalRewards(0, 0, 0, 20)

		if result.PortfolioXP != 5 ||
			result.TotalXP != 5 {
			t.Fatal("Portfolio cap failed")
		}
	})

	t.Run("04_total_historical_cap", func(t *testing.T) {
		result := ResolvePassportHistoricalRewards(
			40, 100, 100, 100,
		)

		if result.TotalXP != 15 {
			t.Fatal("Historical XP exceeded approved cap")
		}
	})

	t.Run("05_reference_badges", func(t *testing.T) {
		below := ResolvePassportHistoricalRewards(0, 2, 2, 0)
		threshold := ResolvePassportHistoricalRewards(0, 3, 3, 0)
		recommended := ResolvePassportHistoricalRewards(0, 5, 5, 0)

		if below.ReferenceVerified ||
			!threshold.ReferenceVerified ||
			threshold.HighlyRecommended ||
			!recommended.HighlyRecommended {
			t.Fatal("Reference badge threshold failed")
		}

		if recommended.TotalXP != 5 {
			t.Fatal("Badge incorrectly awarded additional XP")
		}
	})

	t.Run("06_portfolio_badge", func(t *testing.T) {
		below := ResolvePassportHistoricalRewards(0, 0, 0, 4)
		threshold := ResolvePassportHistoricalRewards(0, 0, 0, 5)

		if below.PortfolioVerified ||
			!threshold.PortfolioVerified ||
			threshold.TotalXP != 5 {
			t.Fatal("Portfolio badge threshold failed")
		}
	})

	t.Run("07_cleaning_account_families", func(t *testing.T) {
		for _, family := range []string{
			"solo", "duo", "small_team", "company",
		} {
			if !PassportHistoricalRewardEligible(family) {
				t.Fatalf("Eligible family rejected: %s", family)
			}
		}

		for _, family := range []string{
			"", "admin", "recruiter",
			"household", "business_client",
		} {
			if PassportHistoricalRewardEligible(family) {
				t.Fatalf("Ineligible family accepted: %s", family)
			}
		}
	})

	t.Run("08_verified_photos_and_videos", func(t *testing.T) {
		for _, kind := range []PassportEvidenceKind{
			PassportWorkPhoto,
			PassportWorkVideo,
		} {
			if !PassportEvidenceRewardEligible(kind, true) ||
				PassportEvidenceRewardEligible(kind, false) {
				t.Fatal("Evidence verification requirement failed")
			}
		}
	})

	t.Run("09_ai_promotional_content_no_xp", func(t *testing.T) {
		if PassportEvidenceRewardEligible(
			PassportAIPromotion, true,
		) || PassportEvidenceRewardEligible(
			PassportAIPromotion, false,
		) {
			t.Fatal("AI promotional content awarded XP")
		}

		if PassportEvidenceRewardEligible("unknown", true) {
			t.Fatal("Unknown evidence awarded XP")
		}
	})

	t.Run("10_recalculation_and_invalid_inputs", func(t *testing.T) {
		before := ResolvePassportHistoricalRewards(16, 5, 5, 5)
		after := ResolvePassportHistoricalRewards(13, 4, 4, 4)
		invalid := ResolvePassportHistoricalRewards(-1, -1, 99, -1)

		if before.TotalXP != 15 ||
			after.TotalXP != 12 ||
			after.HighlyRecommended ||
			after.PortfolioVerified ||
			invalid.TotalXP != 0 ||
			invalid.HighlyRecommended {
			t.Fatal("Reward recalculation failed")
		}
	})
}
