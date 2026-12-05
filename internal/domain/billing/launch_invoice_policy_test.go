package billing

import (
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func TestCommercialLaunchInvoiceAuthorization(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	now := start.AddDate(0, 3, 0)
	expiry := start.AddDate(0, 4, 0)

	cases := []struct {
		name      string
		interval  string
		currency  string
		invoiceAt time.Time
		mutate    func(*commercialpolicy.LaunchSubscriptionPricing)
		allowed   bool
		expected  int64
	}{
		{"valid_monthly", "monthly", "gbp", now, nil, true, 719},
		{"last_valid_instant", "monthly", "gbp", expiry.Add(-time.Nanosecond), nil, true, 719},
		{"exact_expiry", "monthly", "gbp", expiry, nil, false, 0},
		{"after_expiry", "monthly", "gbp", expiry.Add(time.Hour), nil, false, 0},
		{"annual_discount_rejected", "annual", "gbp", now, nil, false, 0},
		{"foreign_currency_rejected", "monthly", "usd", now, nil, false, 0},
		{"invalid_interval", "weekly", "gbp", now, nil, false, 0},
		{"missing_invoice_date", "monthly", "gbp", time.Time{}, nil, false, 0},
		{
			"incorrect_percentage", "monthly", "gbp", now,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.DiscountPercentage = 50
			}, false, 0,
		},
		{
			"incorrect_discount_amount", "monthly", "gbp", now,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.DiscountAmountPence++
			}, false, 0,
		},
		{
			"incorrect_payable_amount", "monthly", "gbp", now,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.PayablePricePence--
			}, false, 0,
		},
		{
			"missing_expiry", "monthly", "gbp", now,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.DiscountEndsAt = nil
			}, false, 0,
		},
		{
			"incorrect_phase", "monthly", "gbp", now,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.Phase = commercialpolicy.PromotionNormalPricing
			}, false, 0,
		},
		{
			"normal_monthly", "monthly", "gbp", expiry,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.Phase = commercialpolicy.PromotionNormalPricing
				p.DiscountPercentage = 0
				p.DiscountAmountPence = 0
				p.DiscountEndsAt = nil
				p.PayablePricePence = p.BasePricePence
			}, true, 899,
		},
		{
			"normal_annual", "annual", "gbp", now,
			func(p *commercialpolicy.LaunchSubscriptionPricing) {
				p.BasePricePence = 8990
				p.PayablePricePence = 8990
				p.DiscountPercentage = 0
				p.DiscountAmountPence = 0
				p.DiscountEndsAt = nil
			}, true, 8990,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pricing, err :=
				commercialpolicy.ResolveLaunchSubscriptionPricing(
					true, start, now,
					"monthly", "standard", 899,
				)

			if err != nil {
				t.Fatal(err)
			}

			if tc.mutate != nil {
				tc.mutate(&pricing)
			}

			result, err := authorizeLaunchInvoice(
				pricing,
				tc.interval,
				tc.currency,
				tc.invoiceAt,
			)

			if !tc.allowed {
				if err == nil {
					t.Fatal("invalid invoice authorized")
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if result.PayableAmountPence != tc.expected {
				t.Fatalf("incorrect amount: %+v", result)
			}
		})
	}
}
