package commercialpolicy

import (
	"errors"
	"testing"
	"time"
)

func TestCommercialLaunchSubscriptionPrices(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	now := start.AddDate(0, 2, 15)
	expiry := start.AddDate(0, 4, 0)

	cases := []struct {
		family     string
		tier       string
		base       int64
		discounted int64
	}{
		{"solo", "standard", 899, 719},
		{"solo", "premium", 1199, 959},
		{"duo", "standard", 1199, 959},
		{"duo", "premium", 1499, 1199},
		{"small_team", "standard", 2000, 1600},
		{"small_team", "premium", 2500, 2000},
		{"company", "standard", 2499, 1999},
		{"company", "premium", 2999, 2399},
		{"recruiter", "standard", 2499, 1999},
		{"recruiter", "premium", 2999, 2399},
		{"household", "standard", 499, 399},
		{"household", "premium", 799, 639},
		{"business_client", "standard", 1499, 1199},
		{"business_client", "premium", 1999, 1599},
	}

	for _, tc := range cases {
		t.Run(
			tc.family+"_"+tc.tier+"_monthly",
			func(t *testing.T) {
				result, err := ResolveLaunchSubscriptionPricing(
					true, start, now,
					"monthly", tc.tier, tc.base,
				)

				if err != nil {
					t.Fatal(err)
				}

				if result.BasePricePence != tc.base ||
					result.PayablePricePence != tc.discounted ||
					result.DiscountPercentage != 20 ||
					result.DiscountAmountPence != tc.base-tc.discounted ||
					result.DiscountEndsAt == nil ||
					!result.DiscountEndsAt.Equal(expiry) {
					t.Fatalf("incorrect monthly pricing: %+v", result)
				}
			},
		)

		t.Run(
			tc.family+"_"+tc.tier+"_annual",
			func(t *testing.T) {
				annual := tc.base * 10

				result, err := ResolveLaunchSubscriptionPricing(
					true, start, now,
					"annual", tc.tier, annual,
				)

				if err != nil {
					t.Fatal(err)
				}

				if result.BasePricePence != annual ||
					result.PayablePricePence != annual ||
					result.DiscountPercentage != 0 ||
					result.DiscountAmountPence != 0 ||
					result.DiscountEndsAt != nil {
					t.Fatalf("annual discount incorrectly applied: %+v", result)
				}
			},
		)
	}
}

func TestCommercialLaunchPricingBoundaries(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	cases := []struct {
		name     string
		enabled  bool
		now      time.Time
		expected int
	}{
		{"disabled_promotion", false, start.AddDate(0, 3, 0), 0},
		{"before_launch", true, start.Add(-time.Second), 0},
		{"exact_launch_start", true, start, 0},
		{"last_free_standard_instant", true, start.AddDate(0, 2, 0).Add(-time.Nanosecond), 0},
		{"exact_month_three_start", true, start.AddDate(0, 2, 0), 20},
		{"last_discounted_instant", true, start.AddDate(0, 4, 0).Add(-time.Nanosecond), 20},
		{"exact_month_five_start", true, start.AddDate(0, 4, 0), 0},
		{"after_promotion", true, start.AddDate(0, 5, 0), 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := ResolveLaunchSubscriptionPricing(
				tc.enabled, start, tc.now,
				"monthly", "standard", 899,
			)

			if err != nil {
				t.Fatal(err)
			}

			if result.DiscountPercentage != tc.expected {
				t.Fatalf("expected %d, got %d",
					tc.expected,
					result.DiscountPercentage,
				)
			}

			if tc.expected == 0 {
				if result.PayablePricePence != 899 ||
					result.DiscountEndsAt != nil {
					t.Fatal("unexpected discount")
				}
			} else {
				if result.PayablePricePence != 719 ||
					result.DiscountEndsAt == nil ||
					!result.DiscountEndsAt.Equal(
						start.AddDate(0, 4, 0),
					) {
					t.Fatal("incorrect discount or expiry")
				}
			}
		})
	}
}

func TestCommercialLaunchPricingInvalidInputs(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	now := start.AddDate(0, 3, 0)

	cases := []struct {
		name     string
		interval string
		tier     string
		price    int64
	}{
		{"zero_price", "monthly", "standard", 0},
		{"negative_price", "monthly", "premium", -899},
		{"unsupported_interval", "weekly", "standard", 899},
		{"unsupported_tier", "monthly", "legacy", 899},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ResolveLaunchSubscriptionPricing(
				true, start, now,
				tc.interval, tc.tier, tc.price,
			)

			if !errors.Is(err, ErrInvalidLaunchPrice) {
				t.Fatalf("expected invalid price, got %v", err)
			}
		})
	}
}
