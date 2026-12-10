package referrals

import (
	"testing"
	"time"
)

func TestCommercialBillingAuthorizationBridge(t *testing.T) {
	paidAt := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)

	valid := func() CommercialBillingPayment {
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

		return CommercialBillingPayment{
			Payment:                payment,
			FirstPaidInvoiceID:     "in_Test",
			PaymentHistoryVerified: true,
			LaunchStart:            paidAt.AddDate(0, -5, 0),
			LaunchEnabled:          true,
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

	accept := func(
		t *testing.T,
		request CommercialBillingPayment,
	) commercialVerifiedPaymentRequest {
		t.Helper()

		result, err :=
			buildCommercialBillingTransactionRequest(request)

		if err != nil {
			t.Fatal(err)
		}

		return result
	}

	reject := func(
		t *testing.T,
		request CommercialBillingPayment,
	) {
		t.Helper()

		if _, err :=
			buildCommercialBillingTransactionRequest(request); err == nil {
			t.Fatal("invalid billing authorization accepted")
		}
	}

	t.Run("01_ordinary_payment_preserved", func(t *testing.T) {
		request := valid()
		request.PaidAuthorization = nil
		request.Payment.AmountPaidPence = 899

		result := accept(t, request)

		if result.Discount != nil ||
			result.PaidAuthorization != nil ||
			result.DiscountAuthorizationVerified ||
			result.Payment != request.Payment {
			t.Fatal("ordinary payment contract changed")
		}
	})

	t.Run("02_verified_checkout_authorization", func(t *testing.T) {
		request := valid()
		result := accept(t, request)

		if result.Discount == nil ||
			result.PaidAuthorization == nil ||
			!result.DiscountAuthorizationVerified ||
			result.PaidAuthorization.SessionID != "cs_Test" {
			t.Fatal("checkout authorization not forwarded")
		}
	})

	t.Run("03_verified_renewal_authorization", func(t *testing.T) {
		request := valid()
		request.PaidAuthorization.SessionID = ""

		result := accept(t, request)

		if result.PaidAuthorization.SessionID != "" ||
			result.Discount == nil {
			t.Fatal("renewal authorization not forwarded")
		}
	})

	t.Run("04_unverified_authorization", func(t *testing.T) {
		request := valid()
		request.PaidAuthorization.Verified = false
		reject(t, request)
	})

	t.Run("05_reward_and_request_identity", func(t *testing.T) {
		request := valid()
		request.PaidAuthorization.RewardID = 0
		reject(t, request)

		request = valid()
		request.PaidAuthorization.RequestID = ""
		reject(t, request)
	})

	t.Run("06_coupon_and_product_identity", func(t *testing.T) {
		request := valid()
		request.PaidAuthorization.CouponID = ""
		reject(t, request)

		request = valid()
		request.PaidAuthorization.ProductID = "price_Test"
		reject(t, request)
	})

	t.Run("07_account_and_plan_ownership", func(t *testing.T) {
		request := valid()
		request.PaidAuthorization.Payment.UserID++
		reject(t, request)

		request = valid()
		request.PaidAuthorization.Payment.PlanID++
		reject(t, request)
	})

	t.Run("08_payment_identity_binding", func(t *testing.T) {
		mutations := []func(*CommercialSubscriptionPayment){
			func(p *CommercialSubscriptionPayment) {
				p.InvoiceID = "in_Other"
			},
			func(p *CommercialSubscriptionPayment) {
				p.CustomerID = "cus_Other"
			},
			func(p *CommercialSubscriptionPayment) {
				p.SubscriptionID = "sub_Other"
			},
			func(p *CommercialSubscriptionPayment) {
				p.PriceID = "price_Other"
			},
			func(p *CommercialSubscriptionPayment) {
				p.AmountPaidPence++
			},
			func(p *CommercialSubscriptionPayment) {
				p.PaidAt = paidAt.Add(time.Second)
			},
		}

		for _, mutate := range mutations {
			request := valid()
			mutate(&request.PaidAuthorization.Payment)
			reject(t, request)
		}
	})

	t.Run("09_discount_evidence_mapping", func(t *testing.T) {
		request := valid()
		result := accept(t, request)
		discount := result.Discount

		if discount.RewardID != 100 ||
			discount.BeneficiaryUserID != 10 ||
			discount.ReservationKey != "referral-request-001" ||
			discount.InvoiceID != "in_Test" ||
			discount.BasePricePence != 899 ||
			discount.DiscountAmountPence != 180 ||
			discount.AmountPaidPence != 719 ||
			!discount.PaidAt.Equal(paidAt) {
			t.Fatal("incorrect discount evidence mapping")
		}
	})

	t.Run("10_history_and_authorization_snapshot", func(t *testing.T) {
		request := valid()
		result := accept(t, request)

		if result.FirstPaidInvoiceID != request.FirstPaidInvoiceID ||
			result.PaymentHistoryVerified != request.PaymentHistoryVerified ||
			!result.LaunchStart.Equal(request.LaunchStart) ||
			result.LaunchEnabled != request.LaunchEnabled {
			t.Fatal("qualification configuration changed")
		}

		request.PaidAuthorization.RewardID = 999

		if result.PaidAuthorization.RewardID != 100 ||
			result.Discount.RewardID != 100 {
			t.Fatal("authorization snapshot not preserved")
		}
	})
}
