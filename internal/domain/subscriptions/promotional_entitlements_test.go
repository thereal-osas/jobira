package subscriptions

import (
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func TestCommercialPromotionalEntitlements(t *testing.T) {
	cases := []struct {
		family       string
		role         string
		applications bool
		posting      bool
		leaderboard  bool
		seats        int
	}{
		{"solo", "cleaner", true, false, true, 0},
		{"duo", "cleaner", true, false, true, 0},
		{"small_team", "cleaner", true, false, true, 0},
		{"company", "company", true, true, true, 4},
		{"recruiter", "recruiter", false, true, false, 0},
		{"household", "client", false, true, false, 0},
		{"business_client", "client", false, true, false, 0},
	}

	for _, tc := range cases {
		t.Run(tc.family, func(t *testing.T) {
			plan := &SubscriptionPlan{
				ID:                           100,
				Name:                         "Standard",
				PlanType:                     tc.family,
				RoleType:                     tc.role,
				SubscriptionTier:             SubscriptionTierStandard,
				BillingInterval:              BillingIntervalMonthly,
				IsActive:                     true,
				ApplicationLimit:             2147483647,
				JobPostLimit:                 2147483647,
				PostingIncluded:              tc.posting,
				ExtraPermanentSeatPricePence: 299,
			}

			access := commercialpolicy.ResolvePromotionalStandardAccess(
				tc.role,
				tc.family,
				"active",
				commercialpolicy.PromotionFreeStandard,
				true,
				false,
			)

			result := buildPromotionalEntitlements(
				access,
				plan,
			)

			if result == nil {
				t.Fatal("eligible promotion rejected")
			}

			if !result.IsPromotional ||
				result.IsActive ||
				result.IsTrial ||
				result.Status != "promotional" ||
				result.SubscriptionTier != SubscriptionTierStandard {
				t.Fatalf("incorrect access identity: %+v", result)
			}

			if result.CanApply != tc.applications ||
				result.UnlimitedApplications != tc.applications ||
				result.CanPostJob != tc.posting ||
				result.UnlimitedJobPosting != tc.posting ||
				result.LeaderboardEnabled != tc.leaderboard ||
				result.IncludePermanentSeats != tc.seats {
				t.Fatalf("incorrect family entitlements: %+v", result)
			}

			if result.ExtraPermanentSeatPricePence != 0 {
				t.Fatal("promotion exposed paid seat purchase price")
			}

			if result.JobRadarEnabled != (tc.family == "solo") ||
				result.JobPulseEnabled != (tc.family == "solo") ||
				result.AnalyticsEnabled != (tc.family == "solo") {
				t.Fatal("incorrect solo feature allocation")
			}

			if !tc.applications && result.ApplicationLimit != 0 {
				t.Fatal("application limit leaked across family")
			}

			if !tc.posting && result.JobPostLimit != 0 {
				t.Fatal("posting limit leaked across family")
			}
		})
	}

	t.Run("disabled_and_invalid_catalogue", func(t *testing.T) {
		access := commercialpolicy.ResolvePromotionalStandardAccess(
			"cleaner",
			"solo",
			"active",
			commercialpolicy.PromotionFreeStandard,
			true,
			false,
		)

		plan := SubscriptionPlan{
			ID:               100,
			RoleType:         "cleaner",
			PlanType:         "solo",
			SubscriptionTier: SubscriptionTierStandard,
			BillingInterval:  BillingIntervalMonthly,
			IsActive:         false,
		}

		if buildPromotionalEntitlements(access, &plan) != nil {
			t.Fatal("disabled Standard plan accepted")
		}

		plan.IsActive = true
		plan.ID = 0

		if buildPromotionalEntitlements(access, &plan) != nil {
			t.Fatal("invalid plan accepted")
		}

		if buildPromotionalEntitlements(access, nil) != nil {
			t.Fatal("missing plan accepted")
		}
	})

	t.Run("premium_and_cross_family_rejected", func(t *testing.T) {
		access := commercialpolicy.ResolvePromotionalStandardAccess(
			"cleaner",
			"solo",
			"active",
			commercialpolicy.PromotionFreeStandard,
			true,
			false,
		)

		plan := SubscriptionPlan{
			ID:               100,
			RoleType:         "cleaner",
			PlanType:         "solo",
			SubscriptionTier: SubscriptionTierPremium,
			BillingInterval:  BillingIntervalMonthly,
			IsActive:         true,
		}

		if buildPromotionalEntitlements(access, &plan) != nil {
			t.Fatal("Premium promotion incorrectly granted")
		}

		plan.SubscriptionTier = SubscriptionTierStandard
		plan.PlanType = "duo"

		if buildPromotionalEntitlements(access, &plan) != nil {
			t.Fatal("cross-family promotion granted")
		}

		plan.PlanType = "solo"
		plan.RoleType = "client"

		if buildPromotionalEntitlements(access, &plan) != nil {
			t.Fatal("invalid role accepted")
		}
	})

	t.Run("expired_promotion_and_annual_catalogue", func(t *testing.T) {
		plan := &SubscriptionPlan{
			ID:               100,
			RoleType:         "cleaner",
			PlanType:         "solo",
			SubscriptionTier: SubscriptionTierStandard,
			BillingInterval:  BillingIntervalMonthly,
			IsActive:         true,
		}

		expired := commercialpolicy.ResolvePromotionalStandardAccess(
			"cleaner",
			"solo",
			"active",
			commercialpolicy.PromotionDiscounted,
			true,
			false,
		)

		if buildPromotionalEntitlements(expired, plan) != nil {
			t.Fatal("expired promotion granted Standard access")
		}

		paid := commercialpolicy.ResolvePromotionalStandardAccess(
			"cleaner",
			"solo",
			"active",
			commercialpolicy.PromotionFreeStandard,
			true,
			true,
		)

		if buildPromotionalEntitlements(paid, plan) != nil {
			t.Fatal("promotion replaced paid subscription")
		}

		eligible := commercialpolicy.ResolvePromotionalStandardAccess(
			"cleaner",
			"solo",
			"active",
			commercialpolicy.PromotionFreeStandard,
			true,
			false,
		)

		plan.BillingInterval = BillingIntervalAnnual

		if buildPromotionalEntitlements(eligible, plan) != nil {
			t.Fatal("annual plan used as promotional template")
		}
	})
}
