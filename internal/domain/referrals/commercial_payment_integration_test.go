package referrals

import (
	"testing"
	"time"
)

func TestCommercialVerifiedPaymentIntegration(t *testing.T) {
	start := time.Date(
		2027, 3, 1, 0, 0, 0, 0, time.UTC,
	)

	now := start.AddDate(0, 5, 0)

	valid := commercialVerifiedPaymentRequest{
		Payment: CommercialSubscriptionPayment{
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
		},
		PaymentHistoryVerified: true,
		FirstPaidInvoiceID:     "in_Test123",
		LaunchStart:            start,
		LaunchEnabled:          true,
	}

	discounted := func() commercialVerifiedPaymentRequest {
		request := valid
		request.Payment.AmountPaidPence = 719
		request.DiscountAuthorizationVerified = true

		request.Discount = &commercialDiscountConsumption{
			RewardID:            1,
			BeneficiaryUserID:   request.Payment.UserID,
			ReservationKey:      "referral_test_123",
			InvoiceID:           request.Payment.InvoiceID,
			BasePricePence:      899,
			DiscountAmountPence: 180,
			AmountPaidPence:     719,
			PaidAt:              request.Payment.PaidAt,
		}

		return request
	}

	accept := func(
		t *testing.T,
		request commercialVerifiedPaymentRequest,
	) {
		t.Helper()

		if err := validateCommercialVerifiedPayment(
			request, now,
		); err != nil {
			t.Fatal(err)
		}
	}

	reject := func(
		t *testing.T,
		request commercialVerifiedPaymentRequest,
	) {
		t.Helper()

		if validateCommercialVerifiedPayment(
			request, now,
		) == nil {
			t.Fatal("invalid payment integration accepted")
		}
	}

	t.Run("01_verified_normal_payment", func(t *testing.T) {
		accept(t, valid)
	})

	t.Run("02_verified_discounted_payment", func(t *testing.T) {
		accept(t, discounted())
	})

	t.Run("03_unverified_payment_history", func(t *testing.T) {
		request := valid
		request.PaymentHistoryVerified = false
		reject(t, request)
	})

	t.Run("04_first_invoice_identity", func(t *testing.T) {
		for _, id := range []string{
			"", "cus_Test", "in_", "in_Test 123",
		} {
			request := valid
			request.FirstPaidInvoiceID = id
			reject(t, request)
		}

		request := valid
		request.FirstPaidInvoiceID = "in_EarlierPayment"
		accept(t, request)
	})

	t.Run("05_discount_authorization", func(t *testing.T) {
		request := discounted()
		request.DiscountAuthorizationVerified = false
		reject(t, request)

		request = valid
		request.DiscountAuthorizationVerified = true
		reject(t, request)
	})

	t.Run("06_discount_payment_identity", func(t *testing.T) {
		request := discounted()
		request.Discount.BeneficiaryUserID = 999
		reject(t, request)

		request = discounted()
		request.Discount.InvoiceID = "in_Other"
		reject(t, request)

		request = discounted()
		request.Payment.AmountPaidPence = 720
		reject(t, request)

		request = discounted()
		request.Discount.PaidAt =
			request.Discount.PaidAt.Add(-time.Second)
		reject(t, request)
	})

	t.Run("07_monthly_and_family_restrictions", func(t *testing.T) {
		request := discounted()
		request.Payment.BillingInterval = "annual"
		reject(t, request)

		request = discounted()
		request.Payment.AccountFamily = "household"
		reject(t, request)

		request = valid
		request.Payment.BillingInterval = "annual"
		request.Payment.AmountPaidPence = 8990
		accept(t, request)
	})

	t.Run("08_permanent_programme_boundary", func(t *testing.T) {
		request := discounted()
		request.Payment.PaidAt =
			start.AddDate(0, 4, 0).Add(-time.Second)

		request.Discount.PaidAt =
			request.Payment.PaidAt

		reject(t, request)

		request.Payment.PaidAt =
			start.AddDate(0, 4, 0)

		request.Discount.PaidAt =
			request.Payment.PaidAt

		accept(t, request)
	})

	t.Run("09_missing_launch_configuration", func(t *testing.T) {
		request := valid
		request.LaunchStart = time.Time{}
		reject(t, request)

		request = discounted()
		request.LaunchEnabled = false
		request.LaunchStart = time.Time{}
		reject(t, request)
	})
}
