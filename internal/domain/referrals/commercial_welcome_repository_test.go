package referrals

import (
	"testing"
	"time"
)

func TestCommercialWelcomeEligibility(t *testing.T) {
	start := time.Date(
		2027, 3, 1, 0, 0, 0, 0, time.UTC,
	)

	valid := commercialWelcomeEligibility{
		UserID:                 10,
		LaunchStart:            start,
		Now:                    start.AddDate(0, 4, 1),
		AccountFamily:          "solo",
		BillingInterval:        "monthly",
		Tier:                   "standard",
		AccountActive:          true,
		PlanAvailable:          true,
		PaymentHistoryVerified: true,
	}

	reject := func(
		t *testing.T,
		mutate func(*commercialWelcomeEligibility),
	) {
		t.Helper()

		input := valid
		mutate(&input)

		if commercialWelcomeEligible(input) {
			t.Fatalf("invalid welcome eligibility: %+v", input)
		}
	}

	t.Run("01_eligible_cleaning_families", func(t *testing.T) {
		for _, family := range []string{
			"solo", "duo", "small_team", "company",
		} {
			input := valid
			input.AccountFamily = family

			if !commercialWelcomeEligible(input) {
				t.Fatalf("eligible family rejected: %s", family)
			}
		}
	})

	t.Run("02_ineligible_account_families", func(t *testing.T) {
		for _, family := range []string{
			"", "household", "business_client",
			"recruiter", "enterprise",
		} {
			reject(t, func(p *commercialWelcomeEligibility) {
				p.AccountFamily = family
			})
		}
	})

	t.Run("03_monthly_only", func(t *testing.T) {
		for _, interval := range []string{
			"", "annual", "weekly", "lifetime",
		} {
			reject(t, func(p *commercialWelcomeEligibility) {
				p.BillingInterval = interval
			})
		}
	})

	t.Run("04_standard_and_premium", func(t *testing.T) {
		for _, tier := range []string{
			"standard", "premium",
		} {
			input := valid
			input.Tier = tier

			if !commercialWelcomeEligible(input) {
				t.Fatalf("eligible tier rejected: %s", tier)
			}
		}

		for _, tier := range []string{
			"", "free", "legacy", "enterprise",
		} {
			reject(t, func(p *commercialWelcomeEligibility) {
				p.Tier = tier
			})
		}
	})

	t.Run("05_launch_boundary", func(t *testing.T) {
		reject(t, func(p *commercialWelcomeEligibility) {
			p.Now = start.AddDate(0, 4, 0).
				Add(-time.Nanosecond)
		})

		input := valid
		input.Now = start.AddDate(0, 4, 0)

		if !commercialWelcomeEligible(input) {
			t.Fatal("permanent programme did not activate")
		}
	})

	t.Run("06_verified_first_payment_history", func(t *testing.T) {
		reject(t, func(p *commercialWelcomeEligibility) {
			p.PaymentHistoryVerified = false
		})

		reject(t, func(p *commercialWelcomeEligibility) {
			p.PreviousPaidSubscription = true
		})

		reject(t, func(p *commercialWelcomeEligibility) {
			p.PaymentHistoryVerified = false
			p.PreviousPaidSubscription = true
		})
	})

	t.Run("07_account_and_plan_status", func(t *testing.T) {
		reject(t, func(p *commercialWelcomeEligibility) {
			p.AccountActive = false
		})

		reject(t, func(p *commercialWelcomeEligibility) {
			p.PlanAvailable = false
		})
	})

	t.Run("08_missing_identity_and_time", func(t *testing.T) {
		reject(t, func(p *commercialWelcomeEligibility) {
			p.UserID = 0
		})

		reject(t, func(p *commercialWelcomeEligibility) {
			p.LaunchStart = time.Time{}
		})

		reject(t, func(p *commercialWelcomeEligibility) {
			p.Now = time.Time{}
		})
	})

	t.Run("09_welcome_discount_no_stacking", func(t *testing.T) {
		input := permanentReferralPricingInput{
			LaunchStart:              start,
			Now:                      valid.Now,
			AccountFamily:            "solo",
			BillingInterval:          "monthly",
			Tier:                     "standard",
			BasePricePence:           899,
			WelcomeDiscountAvailable: true,
			EarnedDiscountMonths:     10,
		}

		result, err := resolvePermanentReferralPricing(input)

		if err != nil ||
			result.PayablePence != 719 ||
			!result.WelcomeDiscountApplied ||
			result.EarnedDiscountApplied ||
			result.EarnedMonthsToConsume != 0 {
			t.Fatalf("welcome discount stacking: %+v %v",
				result, err)
		}
	})
}
