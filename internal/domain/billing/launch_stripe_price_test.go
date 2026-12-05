package billing

import (
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestCommercialStripePriceVerification(t *testing.T) {
	cases := []struct {
		name     string
		interval string
		amount   int64
		id       string
		mutate   func(*stripe.Price)
		allowed  bool
	}{
		{"valid_monthly", "monthly", 899, "price_jobira", nil, true},
		{"valid_annual", "annual", 8990, "price_jobira",
			func(p *stripe.Price) {
				p.UnitAmount = 8990
				p.Recurring.Interval = "year"
			}, true},
		{"wrong_id", "monthly", 899, "price_other", nil, false},
		{"empty_id", "monthly", 899, "", nil, false},
		{"wrong_amount", "monthly", 999, "price_jobira", nil, false},
		{"zero_amount", "monthly", 0, "price_jobira", nil, false},
		{"negative_amount", "monthly", -899, "price_jobira", nil, false},
		{"inactive", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Active = false }, false},
		{"wrong_currency", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Currency = "usd" }, false},
		{"one_time", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Type = "one_time" }, false},
		{"missing_recurring", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Recurring = nil }, false},
		{"two_months", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Recurring.IntervalCount = 2 }, false},
		{"zero_interval_count", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Recurring.IntervalCount = 0 }, false},
		{"wrong_monthly_interval", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Recurring.Interval = "year" }, false},
		{"wrong_annual_interval", "annual", 899, "price_jobira", nil, false},
		{"unsupported_interval", "weekly", 899, "price_jobira", nil, false},
		{"missing_product", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Product = nil }, false},
		{"empty_product", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Product.ID = "" }, false},
		{"wrong_product_prefix", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Product.ID = "price_other" }, false},
		{"empty_product_suffix", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Product.ID = "prod_" }, false},
		{"product_whitespace", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Product.ID = "prod_job ira" }, false},
		{"metered", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Recurring.UsageType = "metered" }, false},
		{"tiered", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.BillingScheme = "tiered" }, false},
		{"missing_usage_type", "monthly", 899, "price_jobira",
			func(p *stripe.Price) { p.Recurring.UsageType = "" }, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			price := &stripe.Price{
				ID:            "price_jobira",
				Active:        true,
				Currency:      "gbp",
				UnitAmount:    899,
				Type:          "recurring",
				BillingScheme: "per_unit",
				Product:       &stripe.Product{ID: "prod_jobira"},
				Recurring: &stripe.PriceRecurring{
					Interval:      "month",
					IntervalCount: 1,
					UsageType:     "licensed",
				},
			}

			if tc.mutate != nil {
				tc.mutate(price)
			}

			product, err := verifyCommercialStripePrice(
				price, tc.id, tc.amount, tc.interval,
			)

			if tc.allowed {
				if err != nil || product != "prod_jobira" {
					t.Fatalf("valid price rejected: %v", err)
				}
			} else if err == nil || product != "" {
				t.Fatal("invalid price authorized")
			}
		})
	}

	t.Run("nil_price", func(t *testing.T) {
		product, err := verifyCommercialStripePrice(
			nil, "price_jobira", 899, "monthly",
		)

		if err == nil || product != "" {
			t.Fatal("nil price authorized")
		}
	})
}

func TestCommercialCatalogueBillingInterval(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	now := start.AddDate(0, 3, 0)

	cases := []struct {
		name     string
		tier     string
		interval string
		amount   int64
		expected int64
	}{
		{"standard_monthly", "standard", "monthly", 899, 719},
		{"premium_monthly", "premium", "monthly", 1199, 959},
		{"standard_annual", "standard", "annual", 8990, 8990},
		{"legacy_monthly", "legacy", "monthly", 1799, 1799},
		{"legacy_annual", "legacy", "annual", 17990, 17990},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			pricing, err := resolveCatalogueLaunchPricing(
				true, start, now,
				tc.interval, tc.tier, tc.amount,
			)

			if err != nil {
				t.Fatal(err)
			}

			if pricing.BillingInterval != tc.interval ||
				pricing.BasePricePence != tc.amount ||
				pricing.PayablePricePence != tc.expected {
				t.Fatalf("incorrect catalogue pricing: %+v", pricing)
			}
		})
	}
}
