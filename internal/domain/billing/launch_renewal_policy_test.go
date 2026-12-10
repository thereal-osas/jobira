package billing

import (
	"testing"
	"time"
)

func TestLaunchRenewalDecision(t *testing.T) {
	launch := time.Date(
		2027, 3, 1, 0, 0, 0, 0, time.UTC,
	)

	discountStart := launch.AddDate(0, 2, 0)
	discountEnd := launch.AddDate(0, 4, 0)

	type input struct {
		enabled       bool
		invoiceAt     time.Time
		interval      string
		tier          string
		currency      string
		amount        int64
		accountActive bool
		planAvailable bool
		cancelled     bool
	}

	cases := []struct {
		name     string
		mutate   func(*input)
		allowed  bool
		discount int64
	}{
		{"monthly_standard", nil, true, 180},

		{"monthly_premium",
			func(i *input) {
				i.tier = "premium"
				i.amount = 1199
			}, true, 240},

		{"month_four",
			func(i *input) {
				i.invoiceAt = launch.AddDate(0, 3, 0)
			}, true, 180},

		{"exact_discount_start",
			func(i *input) {
				i.invoiceAt = discountStart
			}, true, 180},

		{"before_discount_start",
			func(i *input) {
				i.invoiceAt = discountStart.Add(-time.Second)
			}, true, 0},

		{"last_discount_second",
			func(i *input) {
				i.invoiceAt = discountEnd.Add(-time.Second)
			}, true, 180},

		{"exact_discount_expiry",
			func(i *input) {
				i.invoiceAt = discountEnd
			}, true, 0},

		{"after_discount_expiry",
			func(i *input) {
				i.invoiceAt = discountEnd.Add(time.Second)
			}, true, 0},

		{"annual_standard",
			func(i *input) {
				i.interval = "annual"
				i.amount = 8990
			}, true, 0},

		{"annual_premium",
			func(i *input) {
				i.interval = "annual"
				i.tier = "premium"
				i.amount = 11990
			}, true, 0},

		{"promotion_disabled",
			func(i *input) {
				i.enabled = false
			}, true, 0},

		{"before_launch",
			func(i *input) {
				i.invoiceAt = launch.Add(-time.Second)
			}, true, 0},

		{"inactive_account",
			func(i *input) {
				i.accountActive = false
			}, false, 0},

		{"disabled_plan",
			func(i *input) {
				i.planAvailable = false
			}, false, 0},

		{"effective_cancellation",
			func(i *input) {
				i.cancelled = true
			}, false, 0},

		{"wrong_currency",
			func(i *input) {
				i.currency = "usd"
			}, false, 0},

		{"invalid_interval",
			func(i *input) {
				i.interval = "weekly"
			}, false, 0},

		{"invalid_tier",
			func(i *input) {
				i.tier = "unknown"
			}, false, 0},

		{"invalid_amount",
			func(i *input) {
				i.amount = 0
			}, false, 0},

		{"missing_invoice_time",
			func(i *input) {
				i.invoiceAt = time.Time{}
			}, false, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := input{
				enabled:       true,
				invoiceAt:     discountStart.Add(time.Hour),
				interval:      "monthly",
				tier:          "standard",
				currency:      "gbp",
				amount:        899,
				accountActive: true,
				planAvailable: true,
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			decision, err := resolveLaunchRenewalDecision(
				i.enabled,
				launch,
				i.invoiceAt,
				i.interval,
				i.tier,
				i.currency,
				i.amount,
				i.accountActive,
				i.planAvailable,
				i.cancelled,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if !tc.allowed {
				return
			}

			authorization := decision.Authorization

			if authorization.BaseAmountPence != i.amount ||
				authorization.DiscountAmountPence != tc.discount ||
				authorization.PayableAmountPence != i.amount-tc.discount ||
				decision.DiscountRequired != (tc.discount > 0) {
				t.Fatalf(
					"incorrect renewal decision: %+v",
					decision,
				)
			}

			if tc.discount > 0 {
				if authorization.DiscountEndsAt == nil ||
					!authorization.DiscountEndsAt.Equal(discountEnd) {
					t.Fatal("incorrect discount expiry")
				}
			} else if authorization.DiscountEndsAt != nil {
				t.Fatal("unexpected promotional expiry")
			}
		})
	}
}
