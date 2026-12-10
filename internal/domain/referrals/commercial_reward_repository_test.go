package referrals

import (
	"testing"
	"time"
)

func TestCommercialRewardRepositoryEvidence(t *testing.T) {
	now := time.Date(
		2027, 6, 1, 12, 0, 0, 0, time.UTC,
	)

	valid := CommercialSubscriptionPayment{
		UserID:          10,
		PlanID:          20,
		InvoiceID:       "in_Test123",
		CustomerID:      "cus_Test123",
		SubscriptionID:  "sub_Test123",
		PriceID:         "price_Test123",
		AccountFamily:   "solo",
		BillingInterval: "monthly",
		Currency:        "gbp",
		AmountPaidPence: 899,
		PaidAt:          now.Add(-time.Minute),
	}

	reject := func(
		t *testing.T,
		change func(*CommercialSubscriptionPayment),
	) {
		t.Helper()

		payment := valid
		change(&payment)

		if err := validateCommercialSubscriptionPayment(
			payment, now,
		); err == nil {
			t.Fatal("invalid payment accepted")
		}
	}

	t.Run("01_valid_monthly_payment", func(t *testing.T) {
		if err := validateCommercialSubscriptionPayment(
			valid, now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("02_valid_annual_payment", func(t *testing.T) {
		payment := valid
		payment.BillingInterval = "annual"
		payment.AmountPaidPence = 8990

		if err := validateCommercialSubscriptionPayment(
			payment, now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("03_invalid_account_identity", func(t *testing.T) {
		reject(t, func(p *CommercialSubscriptionPayment) {
			p.UserID = 0
		})

		reject(t, func(p *CommercialSubscriptionPayment) {
			p.PlanID = 0
		})
	})

	t.Run("04_invalid_invoice_identity", func(t *testing.T) {
		for _, value := range []string{
			"", "in_", "cus_Test", "in_Test 123",
			"in_Test/123",
		} {
			reject(t, func(p *CommercialSubscriptionPayment) {
				p.InvoiceID = value
			})
		}
	})

	t.Run("05_invalid_stripe_ownership_identifiers", func(t *testing.T) {
		reject(t, func(p *CommercialSubscriptionPayment) {
			p.CustomerID = "sub_Test"
		})

		reject(t, func(p *CommercialSubscriptionPayment) {
			p.SubscriptionID = "cus_Test"
		})

		reject(t, func(p *CommercialSubscriptionPayment) {
			p.PriceID = "prod_Test"
		})
	})

	t.Run("06_nonpositive_payment", func(t *testing.T) {
		for _, amount := range []int64{0, -1, -899} {
			reject(t, func(p *CommercialSubscriptionPayment) {
				p.AmountPaidPence = amount
			})
		}
	})

	t.Run("07_currency_restrictions", func(t *testing.T) {
		for _, currency := range []string{
			"", "usd", "eur", "GBP",
		} {
			reject(t, func(p *CommercialSubscriptionPayment) {
				p.Currency = currency
			})
		}
	})

	t.Run("08_payment_timestamp_restrictions", func(t *testing.T) {
		reject(t, func(p *CommercialSubscriptionPayment) {
			p.PaidAt = time.Time{}
		})

		reject(t, func(p *CommercialSubscriptionPayment) {
			p.PaidAt = now.Add(time.Second)
		})

		if err := validateCommercialSubscriptionPayment(
			valid, time.Time{},
		); err == nil {
			t.Fatal("zero validation time accepted")
		}
	})

	t.Run("09_account_family_restrictions", func(t *testing.T) {
		for _, family := range []string{
			"solo", "duo", "small_team", "company",
		} {
			if !commercialCleaningFamily(family) {
				t.Fatalf("cleaning family rejected: %s", family)
			}

			payment := valid
			payment.AccountFamily = family

			if err := validateCommercialSubscriptionPayment(
				payment, now,
			); err != nil {
				t.Fatal(err)
			}
		}

		for _, family := range []string{
			"household", "business_client", "recruiter",
		} {
			if commercialCleaningFamily(family) {
				t.Fatalf("non-cleaning family accepted: %s", family)
			}

			payment := valid
			payment.AccountFamily = family

			if err := validateCommercialSubscriptionPayment(
				payment, now,
			); err != nil {
				t.Fatal(err)
			}
		}

		reject(t, func(p *CommercialSubscriptionPayment) {
			p.AccountFamily = "enterprise"
		})
	})

	t.Run("10_billing_interval_restrictions", func(t *testing.T) {
		for _, interval := range []string{
			"", "weekly", "month", "year", "lifetime",
		} {
			reject(t, func(p *CommercialSubscriptionPayment) {
				p.BillingInterval = interval
			})
		}
	})
}
