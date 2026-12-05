package referrals

import (
	"testing"
	"time"
)

func TestCommercialReferralCombined(t *testing.T) {
	start := time.Date(
		2027, 3, 1, 0, 0, 0, 0, time.UTC,
	)

	launchNow := start.AddDate(0, 2, 15)
	permanentNow := start.AddDate(0, 5, 0)

	evidence := commercialReferralPaymentEvidence{
		ReferrerID:      1,
		ReferredUserID:  2,
		InvoiceID:       "in_test",
		CustomerID:      "cus_test",
		SubscriptionID:  "sub_test",
		Currency:        "gbp",
		PaymentKind:     "subscription",
		AmountPaidPence: 899,
		PaidAt:          permanentNow.Add(-time.Minute),
		Verified:        true,
		Paid:            true,
	}

	pricing := permanentReferralPricingInput{
		LaunchEnabled:        true,
		LaunchStart:          start,
		Now:                  permanentNow,
		AccountFamily:        "solo",
		BillingInterval:      "monthly",
		Tier:                 "standard",
		BasePricePence:       899,
		EarnedDiscountMonths: 1,
	}

	t.Run("01_paid_subscription_qualification", func(t *testing.T) {
		result := resolveCommercialReferralQualification(
			evidence, "", false, permanentNow,
		)

		if !result.Qualifies ||
			result.PointsDelta != 2 ||
			result.ReversePoints ||
			result.RevokeFutureBenefits {
			t.Fatalf("incorrect qualification: %+v", result)
		}
	})

	t.Run("02_invalid_payment_rejection", func(t *testing.T) {
		cases := []struct {
			name   string
			mutate func(*commercialReferralPaymentEvidence)
		}{
			{"unverified", func(e *commercialReferralPaymentEvidence) {
				e.Verified = false
			}},
			{"unpaid", func(e *commercialReferralPaymentEvidence) {
				e.Paid = false
			}},
			{"free_payment", func(e *commercialReferralPaymentEvidence) {
				e.AmountPaidPence = 0
			}},
			{"negative_payment", func(e *commercialReferralPaymentEvidence) {
				e.AmountPaidPence = -1
			}},
			{"payg", func(e *commercialReferralPaymentEvidence) {
				e.PaymentKind = "payg"
			}},
			{"seat_purchase", func(e *commercialReferralPaymentEvidence) {
				e.PaymentKind = "company_seat"
			}},
			{"self_referral", func(e *commercialReferralPaymentEvidence) {
				e.ReferrerID = e.ReferredUserID
			}},
			{"missing_referrer", func(e *commercialReferralPaymentEvidence) {
				e.ReferrerID = 0
			}},
			{"missing_referred_user", func(e *commercialReferralPaymentEvidence) {
				e.ReferredUserID = 0
			}},
			{"wrong_currency", func(e *commercialReferralPaymentEvidence) {
				e.Currency = "usd"
			}},
			{"missing_invoice", func(e *commercialReferralPaymentEvidence) {
				e.InvoiceID = ""
			}},
			{"missing_customer", func(e *commercialReferralPaymentEvidence) {
				e.CustomerID = ""
			}},
			{"missing_subscription", func(e *commercialReferralPaymentEvidence) {
				e.SubscriptionID = ""
			}},
			{"future_payment", func(e *commercialReferralPaymentEvidence) {
				e.PaidAt = permanentNow.Add(time.Hour)
			}},
			{"missing_payment_time", func(e *commercialReferralPaymentEvidence) {
				e.PaidAt = time.Time{}
			}},
			{"already_refunded", func(e *commercialReferralPaymentEvidence) {
				e.FullyRefunded = true
			}},
			{"lost_dispute", func(e *commercialReferralPaymentEvidence) {
				e.DisputeLost = true
			}},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				e := evidence
				tc.mutate(&e)

				result := resolveCommercialReferralQualification(
					e, "", false, permanentNow,
				)

				if result != (commercialReferralQualification{}) {
					t.Fatalf("invalid payment qualified: %+v", result)
				}
			})
		}
	})

	t.Run("03_duplicate_reward_protection", func(t *testing.T) {
		cases := []struct {
			invoice string
			active  bool
		}{
			{"in_test", true},
			{"in_previous", true},
			{"in_previous", false},
			{"", true},
		}

		for _, tc := range cases {
			result := resolveCommercialReferralQualification(
				evidence,
				tc.invoice,
				tc.active,
				permanentNow,
			)

			if result != (commercialReferralQualification{}) {
				t.Fatalf("duplicate reward: %+v", result)
			}
		}
	})

	t.Run("04_refund_dispute_reversal", func(t *testing.T) {
		for _, dispute := range []bool{false, true} {
			e := evidence
			e.FullyRefunded = !dispute
			e.DisputeLost = dispute

			result := resolveCommercialReferralQualification(
				e, e.InvoiceID, true, permanentNow,
			)

			if result.Qualifies ||
				!result.ReversePoints ||
				!result.RevokeFutureBenefits ||
				result.PointsDelta != -2 {
				t.Fatalf("incorrect reversal: %+v", result)
			}

			unrelated := resolveCommercialReferralQualification(
				e, "in_unrelated", true, permanentNow,
			)

			duplicate := resolveCommercialReferralQualification(
				e, e.InvoiceID, false, permanentNow,
			)

			if unrelated.PointsDelta != 0 ||
				duplicate.PointsDelta != 0 {
				t.Fatal("unrelated or duplicate reversal")
			}
		}
	})

	t.Run("05_launch_catalogue", func(t *testing.T) {
		cases := []struct {
			name     string
			standard int64
			premium  int64
			payable  int64
		}{
			{"solo", 899, 1199, 719},
			{"duo", 1199, 1499, 959},
			{"small_team", 2000, 2500, 1600},
			{"company", 2499, 2999, 1999},
			{"recruiter", 2499, 2999, 1999},
			{"business_client", 1499, 1999, 1199},
			{"household", 499, 799, 399},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				result, err := resolveCommercialReferralPremiumPricing(
					true, start, launchNow,
					"monthly", "premium",
					tc.standard, tc.premium, true,
				)

				if err != nil ||
					result.PayablePence != tc.payable ||
					!result.ReferralBenefitApplied ||
					result.TierSavingPence !=
						tc.premium-tc.standard ||
					result.BenefitEndsAt == nil ||
					!result.BenefitEndsAt.Equal(
						start.AddDate(0, 4, 0),
					) {
					t.Fatalf("incorrect launch price: %+v %v", result, err)
				}
			})
		}
	})

	t.Run("06_launch_boundaries", func(t *testing.T) {
		cases := []struct {
			name     string
			now      time.Time
			enabled  bool
			interval string
			active   bool
			expected int64
			benefit  bool
		}{
			{"before_discount", start.AddDate(0, 2, 0).
				Add(-time.Second), true, "monthly", true, 1199, false},

			{"exact_start", start.AddDate(0, 2, 0),
				true, "monthly", true, 719, true},

			{"last_second", start.AddDate(0, 4, 0).
				Add(-time.Second), true, "monthly", true, 719, true},

			{"month_five", start.AddDate(0, 4, 0),
				true, "monthly", true, 1199, false},

			{"revoked", launchNow,
				true, "monthly", false, 959, false},

			{"disabled", launchNow,
				false, "monthly", true, 1199, false},

			{"annual", launchNow,
				true, "annual", true, 1199, false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				result, err := resolveCommercialReferralPremiumPricing(
					tc.enabled, start, tc.now,
					tc.interval, "premium",
					899, 1199, tc.active,
				)

				if err != nil ||
					result.PayablePence != tc.expected ||
					result.ReferralBenefitApplied != tc.benefit {
					t.Fatalf("incorrect boundary: %+v %v", result, err)
				}
			})
		}
	})

	t.Run("07_permanent_catalogue", func(t *testing.T) {
		cases := []struct {
			family   string
			tier     string
			base     int64
			expected int64
		}{
			{"solo", "standard", 899, 719},
			{"solo", "premium", 1199, 959},
			{"duo", "standard", 1199, 959},
			{"duo", "premium", 1499, 1199},
			{"small_team", "standard", 2000, 1600},
			{"small_team", "premium", 2500, 2000},
			{"company", "standard", 2499, 1999},
			{"company", "premium", 2999, 2399},
		}

		for _, tc := range cases {
			t.Run(tc.family+"_"+tc.tier, func(t *testing.T) {
				input := pricing
				input.AccountFamily = tc.family
				input.Tier = tc.tier
				input.BasePricePence = tc.base

				result, err := resolvePermanentReferralPricing(input)

				if err != nil ||
					result.PayablePence != tc.expected ||
					result.DiscountPercentage != 20 ||
					!result.EarnedDiscountApplied ||
					result.EarnedMonthsToConsume != 1 {
					t.Fatalf("incorrect permanent price: %+v %v", result, err)
				}
			})
		}
	})

	t.Run("08_permanent_eligibility", func(t *testing.T) {
		for _, family := range []string{
			"household", "business_client", "recruiter", "unknown",
		} {
			input := pricing
			input.AccountFamily = family

			result, err := resolvePermanentReferralPricing(input)

			if err != nil ||
				result.PayablePence != 899 ||
				result.EarnedDiscountApplied {
				t.Fatalf("ineligible family received discount: %s", family)
			}
		}

		input := pricing
		input.BillingInterval = "annual"
		input.BasePricePence = 8990

		result, err := resolvePermanentReferralPricing(input)

		if err != nil ||
			result.PayablePence != 8990 ||
			result.EarnedDiscountApplied {
			t.Fatal("annual discount incorrectly applied")
		}

		input = pricing
		input.Now = start.AddDate(0, 4, 0).Add(-time.Second)

		result, err = resolvePermanentReferralPricing(input)

		if err != nil || result.PayablePence != 899 {
			t.Fatal("permanent discount started early")
		}

		input.Now = start.AddDate(0, 4, 0)

		result, err = resolvePermanentReferralPricing(input)

		if err != nil || result.PayablePence != 719 {
			t.Fatal("permanent discount did not start")
		}

		input = pricing
		input.EarnedDiscountMonths = -1

		if _, err := resolvePermanentReferralPricing(input); err == nil {
			t.Fatal("negative reward balance accepted")
		}
	})

	t.Run("09_accumulation_no_stacking", func(t *testing.T) {
		for _, balance := range []int64{1, 5, 20, 1000000} {
			input := pricing
			input.EarnedDiscountMonths = balance

			result, err := resolvePermanentReferralPricing(input)

			if err != nil ||
				result.PayablePence != 719 ||
				result.EarnedMonthsToConsume != 1 {
				t.Fatalf("discount stacking with balance %d", balance)
			}

			input.WelcomeDiscountAvailable = true

			result, err = resolvePermanentReferralPricing(input)

			if err != nil ||
				result.PayablePence != 719 ||
				!result.WelcomeDiscountApplied ||
				result.EarnedDiscountApplied ||
				result.EarnedMonthsToConsume != 0 {
				t.Fatal("welcome and earned discounts stacked")
			}
		}

		input := pricing
		input.EarnedDiscountMonths = 0

		result, err := resolvePermanentReferralPricing(input)

		if err != nil || result.PayablePence != 899 {
			t.Fatal("discount without reward")
		}
	})

	t.Run("10_permanent_reward_and_reversal", func(t *testing.T) {
		qualification := resolveCommercialReferralQualification(
			evidence, "", false, permanentNow,
		)

		families := []string{
			"solo", "duo", "small_team", "company",
		}

		for _, referrer := range families {
			for _, referred := range families {
				result := resolvePermanentReferralReward(
					start, permanentNow,
					referrer, referred,
					"monthly", qualification,
				)

				if result.AwardDiscountMonths != 1 ||
					result.AwardPoints != 2 ||
					result.RevokeUnusedDiscount {
					t.Fatalf(
						"incorrect reward %s -> %s: %+v",
						referrer, referred, result,
					)
				}
			}
		}

		excluded := resolvePermanentReferralReward(
			start, permanentNow,
			"household", "solo",
			"monthly", qualification,
		)

		early := resolvePermanentReferralReward(
			start, launchNow,
			"solo", "company",
			"monthly", qualification,
		)

		annual := resolvePermanentReferralReward(
			start, permanentNow,
			"solo", "company",
			"annual", qualification,
		)

		duplicate := resolvePermanentReferralReward(
			start, permanentNow,
			"solo", "company",
			"monthly", commercialReferralQualification{},
		)

		for _, result := range []permanentReferralRewardDecision{
			excluded, early, annual, duplicate,
		} {
			if result != (permanentReferralRewardDecision{}) {
				t.Fatalf("ineligible discount reward: %+v", result)
			}
		}

		refunded := evidence
		refunded.FullyRefunded = true

		reversal := resolveCommercialReferralQualification(
			refunded, evidence.InvoiceID, true, permanentNow,
		)

		result := resolvePermanentReferralReward(
			start, permanentNow,
			"solo", "company",
			"monthly", reversal,
		)

		if !result.RevokeUnusedDiscount ||
			result.ReversePoints != -2 ||
			result.AwardDiscountMonths != 0 ||
			result.AwardPoints != 0 {
			t.Fatalf("incorrect permanent reversal: %+v", result)
		}
	})
}
