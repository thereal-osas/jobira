package billing

import (
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func TestCommercialCatalogueCheckoutPricing(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	discounted := start.AddDate(0, 3, 0)

	cases := []struct {
		name     string
		enabled  bool
		started  time.Time
		now      time.Time
		interval string
		tier     string
		amount   int64
		expected int64
		blocked  bool
	}{
		{"standard_monthly", true, start, discounted, "monthly", "standard", 899, 719, true},
		{"premium_monthly", true, start, discounted, "monthly", "premium", 1199, 959, true},
		{"standard_annual", true, start, discounted, "annual", "standard", 8990, 8990, false},
		{"premium_annual", true, start, discounted, "annual", "premium", 11990, 11990, false},
		{"legacy_monthly", true, start, discounted, "monthly", "legacy", 1799, 1799, false},
		{"legacy_annual", true, start, discounted, "annual", "legacy", 17990, 17990, false},
		{"disabled_promotion", false, start, discounted, "monthly", "standard", 899, 899, false},
		{"missing_launch_start", true, time.Time{}, discounted, "monthly", "standard", 899, 899, false},
		{"before_launch", true, start, start.Add(-time.Second), "monthly", "standard", 899, 899, false},
		{"free_standard_phase", true, start, start.AddDate(0, 1, 0), "monthly", "standard", 899, 899, false},
		{"month_three_start", true, start, start.AddDate(0, 2, 0), "monthly", "standard", 899, 719, true},
		{"month_four_last_instant", true, start, start.AddDate(0, 4, 0).Add(-time.Nanosecond), "monthly", "standard", 899, 719, true},
		{"month_five_start", true, start, start.AddDate(0, 4, 0), "monthly", "standard", 899, 899, false},
		{"catalogue_price_not_hardcoded", true, start, discounted, "monthly", "premium", 4321, 3457, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pricing, err := resolveCatalogueLaunchPricing(
				tc.enabled,
				tc.started,
				tc.now,
				tc.interval,
				tc.tier,
				tc.amount,
			)

			if err != nil {
				t.Fatal(err)
			}

			if pricing.BasePricePence != tc.amount ||
				pricing.PayablePricePence != tc.expected {
				t.Fatalf("incorrect pricing: %+v", pricing)
			}

			err = validateLaunchCheckoutRelease(pricing)

			if tc.blocked {
				if !errors.Is(err, ErrLaunchDiscountNotReady) {
					t.Fatalf("discounted checkout not blocked: %v", err)
				}
			} else if err != nil {
				t.Fatalf("normal checkout rejected: %v", err)
			}
		})
	}
}

func TestCommercialLaunchCheckoutInvalidPricing(t *testing.T) {
	cases := []struct {
		name     string
		pricing  commercialpolicy.LaunchSubscriptionPricing
		expected error
	}{
		{
			"zero_base_price",
			commercialpolicy.LaunchSubscriptionPricing{},
			ErrInvalidInput,
		},
		{
			"negative_base_price",
			commercialpolicy.LaunchSubscriptionPricing{
				BasePricePence:    -1,
				PayablePricePence: -1,
			},
			ErrInvalidInput,
		},
		{
			"unbound_discount_percentage",
			commercialpolicy.LaunchSubscriptionPricing{
				BasePricePence:     899,
				PayablePricePence:  899,
				DiscountPercentage: 20,
			},
			ErrLaunchDiscountNotReady,
		},
		{
			"unbound_discount_amount",
			commercialpolicy.LaunchSubscriptionPricing{
				BasePricePence:      899,
				PayablePricePence:   899,
				DiscountAmountPence: 180,
			},
			ErrLaunchDiscountNotReady,
		},
		{
			"unexpected_payable_amount",
			commercialpolicy.LaunchSubscriptionPricing{
				BasePricePence:    899,
				PayablePricePence: 719,
			},
			ErrLaunchDiscountNotReady,
		},
		{
			"unexpected_expiry",
			commercialpolicy.LaunchSubscriptionPricing{
				BasePricePence:    899,
				PayablePricePence: 899,
				DiscountEndsAt: func() *time.Time {
					value := time.Now().UTC()
					return &value
				}(),
			},
			ErrLaunchDiscountNotReady,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := validateLaunchCheckoutRelease(tc.pricing)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					err,
				)
			}
		})
	}
}
