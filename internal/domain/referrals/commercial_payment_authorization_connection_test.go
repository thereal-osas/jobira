package referrals

import (
	"testing"
	"time"
)

func TestCommercialAuthorizationConnection(t *testing.T) {
	paidAt := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)

	valid := func() commercialVerifiedPaymentRequest {
		payment := CommercialSubscriptionPayment{
			UserID:          10,
			PlanID:          20,
			InvoiceID:       "in_Test",
			CustomerID:      "cus_Test",
			SubscriptionID:  "sub_Test",
			PriceID:         "price_Test",
			AccountFamily:   "solo",
			BillingInterval: "monthly",
			Currency:        "gbp",
			AmountPaidPence: 719,
			PaidAt:          paidAt,
		}

		return commercialVerifiedPaymentRequest{
			Payment:                       payment,
			PaymentHistoryVerified:        true,
			FirstPaidInvoiceID:            "in_Test",
			LaunchEnabled:                 true,
			LaunchStart:                   paidAt.AddDate(0, -5, 0),
			DiscountAuthorizationVerified: true,
			Discount: &commercialDiscountConsumption{
				RewardID:            100,
				BeneficiaryUserID:   10,
				ReservationKey:      "referral-request-001",
				InvoiceID:           "in_Test",
				BasePricePence:      899,
				DiscountAmountPence: 180,
				AmountPaidPence:     719,
				PaidAt:              paidAt,
			},
			PaidAuthorization: &CommercialPaidAuthorizationEvidence{
				RequestID:           "referral-request-001",
				RewardID:            100,
				CouponID:            "coupon_Test",
				SessionID:           "cs_Test",
				ProductID:           "prod_Test",
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				Payment:             payment,
				Verified:            true,
			},
		}
	}

	accept := func(t *testing.T, r commercialVerifiedPaymentRequest) {
		t.Helper()

		if err := validateCommercialAuthorizationConnection(r); err != nil {
			t.Fatal(err)
		}
	}

	reject := func(t *testing.T, r commercialVerifiedPaymentRequest) {
		t.Helper()

		if validateCommercialAuthorizationConnection(r) == nil {
			t.Fatal("invalid authorization connection accepted")
		}
	}

	t.Run("01_normal_payment_preserved", func(t *testing.T) {
		r := valid()
		r.Discount = nil
		r.PaidAuthorization = nil
		r.DiscountAuthorizationVerified = false
		accept(t, r)
	})

	t.Run("02_verified_discount_connection", func(t *testing.T) {
		accept(t, valid())
	})

	t.Run("03_missing_authorization_rejected", func(t *testing.T) {
		r := valid()
		r.PaidAuthorization = nil
		reject(t, r)
	})

	t.Run("04_unverified_authorization_rejected", func(t *testing.T) {
		r := valid()
		r.PaidAuthorization.Verified = false
		reject(t, r)

		r = valid()
		r.DiscountAuthorizationVerified = false
		reject(t, r)
	})

	t.Run("05_unexpected_discount_evidence", func(t *testing.T) {
		r := valid()
		r.Discount = nil
		reject(t, r)

		r = valid()
		r.Discount = nil
		r.PaidAuthorization = nil
		reject(t, r)
	})

	t.Run("06_reward_and_request_binding", func(t *testing.T) {
		r := valid()
		r.PaidAuthorization.RewardID++
		reject(t, r)

		r = valid()
		r.PaidAuthorization.RequestID = "other-request"
		reject(t, r)

		r = valid()
		r.Discount.RewardID = 0
		r.PaidAuthorization.RewardID = 0
		reject(t, r)
	})

	t.Run("07_coupon_and_product_identity", func(t *testing.T) {
		r := valid()
		r.PaidAuthorization.CouponID = ""
		reject(t, r)

		r = valid()
		r.PaidAuthorization.ProductID = "price_Test"
		reject(t, r)
	})

	t.Run("08_account_and_plan_binding", func(t *testing.T) {
		r := valid()
		r.PaidAuthorization.Payment.UserID++
		reject(t, r)

		r = valid()
		r.PaidAuthorization.Payment.PlanID++
		reject(t, r)

		r = valid()
		r.Discount.BeneficiaryUserID++
		reject(t, r)
	})

	t.Run("09_exact_payment_and_financial_binding", func(t *testing.T) {
		mutations := []func(*commercialVerifiedPaymentRequest){
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.Payment.InvoiceID = "in_Other"
			},
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.Payment.CustomerID = "cus_Other"
			},
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.Payment.SubscriptionID = "sub_Other"
			},
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.Payment.PriceID = "price_Other"
			},
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.BaseAmountPence++
			},
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.DiscountAmountPence++
			},
			func(r *commercialVerifiedPaymentRequest) {
				r.PaidAuthorization.Payment.AmountPaidPence++
			},
		}

		for _, mutate := range mutations {
			r := valid()
			mutate(&r)
			reject(t, r)
		}
	})

	t.Run("10_family_interval_currency_and_timestamp", func(t *testing.T) {
		r := valid()
		r.PaidAuthorization.Payment.AccountFamily = "duo"
		reject(t, r)

		r = valid()
		r.PaidAuthorization.Payment.BillingInterval = "annual"
		reject(t, r)

		r = valid()
		r.PaidAuthorization.Payment.Currency = "usd"
		reject(t, r)

		r = valid()
		r.PaidAuthorization.Payment.PaidAt = paidAt.Add(time.Second)
		reject(t, r)

		r = valid()
		r.Discount.PaidAt = paidAt.Add(time.Second)
		reject(t, r)

		r = valid()
		r.PaidAuthorization.Payment.PaidAt = paidAt.Add(time.Millisecond)
		accept(t, r)
	})
}
