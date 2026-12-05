package billing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

func TestCommercialReferralDiscountedInvoice(t *testing.T) {
	now := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)
	paidAt := now.Add(-time.Minute)

	type fixture struct {
		request       referrals.CommercialBillingPayment
		authorization *referrals.CommercialPaymentAuthorization
		details       launchStripeInvoiceDetails
		productID     string
		reason        string
		session       *stripe.CheckoutSession
	}

	valid := func(t *testing.T) fixture {
		t.Helper()

		payment := referrals.CommercialSubscriptionPayment{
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

		session := new(stripe.CheckoutSession)

		raw := `{
            "id":"cs_Test",
            "mode":"subscription",
            "status":"complete",
            "payment_status":"paid",
            "currency":"gbp",
            "customer":"cus_Test",
            "subscription":"sub_Test",
            "invoice":"in_Test",
            "amount_subtotal":899,
            "amount_total":719,
            "total_details":{
                "amount_discount":180,
                "amount_tax":0,
                "amount_shipping":0
            }
        }`

		if err := json.Unmarshal([]byte(raw), session); err != nil {
			t.Fatal(err)
		}

		return fixture{
			request: referrals.CommercialBillingPayment{
				Payment:                payment,
				FirstPaidInvoiceID:     "in_Test",
				PaymentHistoryVerified: true,
				LaunchStart:            now.AddDate(0, -5, 0),
				LaunchEnabled:          true,
			},
			authorization: &referrals.CommercialPaymentAuthorization{
				RequestID:           "referral-request-001",
				RewardID:            100,
				UserID:              10,
				PlanID:              20,
				Kind:                "checkout",
				CustomerID:          "cus_Test",
				PriceID:             "price_Test",
				ProductID:           "prod_Test",
				CouponID:            "coupon_Test",
				SessionID:           "cs_Test",
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
				AuthorizedAt:        now.Add(-time.Hour),
				ExpiresAt:           now.Add(time.Hour),
				Status:              "submitted",
			},
			details: launchStripeInvoiceDetails{
				InvoiceID:           "in_Test",
				CustomerID:          "cus_Test",
				SubscriptionID:      "sub_Test",
				PriceID:             "price_Test",
				CouponID:            "coupon_Test",
				PaidAt:              paidAt,
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
			},
			productID: "prod_Test",
			reason:    "subscription_create",
			session:   session,
		}
	}

	run := func(f fixture) (
		referrals.CommercialBillingPayment, error,
	) {
		return buildCommercialReferralDiscountedPayment(
			f.request,
			f.authorization,
			f.details,
			f.productID,
			f.reason,
			f.session,
			now,
		)
	}

	accept := func(t *testing.T, f fixture) {
		t.Helper()

		result, err := run(f)

		if err != nil {
			t.Fatal(err)
		}

		evidence := result.PaidAuthorization

		if evidence == nil ||
			!evidence.Verified ||
			evidence.RequestID != f.authorization.RequestID ||
			evidence.RewardID != f.authorization.RewardID ||
			evidence.Payment != f.request.Payment ||
			evidence.CouponID != f.details.CouponID ||
			evidence.ProductID != f.productID ||
			evidence.BaseAmountPence != f.details.BaseAmountPence ||
			evidence.DiscountAmountPence != f.details.DiscountAmountPence {
			t.Fatal("incorrect verified authorization evidence")
		}
	}

	reject := func(t *testing.T, f fixture) {
		t.Helper()

		if _, err := run(f); err == nil {
			t.Fatal("invalid discounted invoice accepted")
		}
	}

	renewal := func(t *testing.T) fixture {
		f := valid(t)

		f.authorization.Kind = "renewal"
		f.authorization.SessionID = ""
		f.authorization.SubscriptionID = "sub_Test"
		f.authorization.InvoiceID = "in_Test"
		f.reason = "subscription_cycle"
		f.session = nil

		return f
	}

	t.Run("01_verified_checkout", func(t *testing.T) {
		accept(t, valid(t))
	})

	t.Run("02_verified_renewal", func(t *testing.T) {
		accept(t, renewal(t))
	})

	t.Run("03_ordinary_and_discounted_dispatch", func(t *testing.T) {
		ordinary := &stripe.Invoice{
			Subtotal: 899,
			Total:    899,
		}

		if commercialReferralInvoiceHasDiscount(ordinary) {
			t.Fatal("ordinary invoice misclassified")
		}

		ordinary.Total = 719

		if !commercialReferralInvoiceHasDiscount(ordinary) {
			t.Fatal("discounted invoice not detected")
		}

		if commercialReferralInvoiceHasDiscount(nil) {
			t.Fatal("nil invoice misclassified")
		}
	})

	t.Run("04_persistent_authorization_required", func(t *testing.T) {
		f := valid(t)
		f.authorization = nil
		reject(t, f)

		f = valid(t)
		f.authorization.RewardID = 0
		reject(t, f)

		f = valid(t)
		f.authorization.RequestID = ""
		reject(t, f)

		f = valid(t)
		f.request.PaymentHistoryVerified = false
		reject(t, f)
	})

	t.Run("05_account_and_catalogue_binding", func(t *testing.T) {
		mutations := []func(*fixture){
			func(f *fixture) {
				f.authorization.UserID++
			},
			func(f *fixture) {
				f.authorization.PlanID++
			},
			func(f *fixture) {
				f.authorization.CustomerID = "cus_Other"
			},
			func(f *fixture) {
				f.authorization.PriceID = "price_Other"
			},
			func(f *fixture) {
				f.productID = "prod_Other"
			},
			func(f *fixture) {
				f.details.CouponID = "coupon_Other"
			},
		}

		for _, mutate := range mutations {
			f := valid(t)
			mutate(&f)
			reject(t, f)
		}
	})

	t.Run("06_exact_financial_amounts", func(t *testing.T) {
		mutations := []func(*fixture){
			func(f *fixture) {
				f.details.BaseAmountPence++
			},
			func(f *fixture) {
				f.details.DiscountAmountPence++
			},
			func(f *fixture) {
				f.details.PayableAmountPence++
			},
			func(f *fixture) {
				f.request.Payment.AmountPaidPence++
			},
			func(f *fixture) {
				f.authorization.PayableAmountPence++
			},
			func(f *fixture) {
				f.details.DiscountAmountPence = 100
				f.authorization.DiscountAmountPence = 100
				f.details.PayableAmountPence = 799
				f.authorization.PayableAmountPence = 799
				f.request.Payment.AmountPaidPence = 799
			},
		}

		for _, mutate := range mutations {
			f := valid(t)
			mutate(&f)
			reject(t, f)
		}
	})

	t.Run("07_checkout_session_ownership", func(t *testing.T) {
		mutations := []func(*fixture){
			func(f *fixture) {
				f.session = nil
			},
			func(f *fixture) {
				f.session.ID = "cs_Other"
			},
			func(f *fixture) {
				f.session.Customer.ID = "cus_Other"
			},
			func(f *fixture) {
				f.session.Subscription.ID = "sub_Other"
			},
			func(f *fixture) {
				f.session.Invoice.ID = "in_Other"
			},
			func(f *fixture) {
				f.session.PaymentStatus = "unpaid"
			},
			func(f *fixture) {
				f.session.AmountTotal++
			},
			func(f *fixture) {
				f.session.TotalDetails.AmountDiscount++
			},
			func(f *fixture) {
				f.session.TotalDetails.AmountTax = 1
			},
		}

		for _, mutate := range mutations {
			f := valid(t)
			mutate(&f)
			reject(t, f)
		}
	})

	t.Run("08_renewal_identity_and_kind", func(t *testing.T) {
		mutations := []func(*fixture){
			func(f *fixture) {
				f.authorization.InvoiceID = "in_Other"
			},
			func(f *fixture) {
				f.authorization.SubscriptionID = "sub_Other"
			},
			func(f *fixture) {
				f.authorization.SessionID = "cs_Test"
			},
			func(f *fixture) {
				f.reason = "subscription_create"
			},
			func(f *fixture) {
				f.authorization.Kind = "unknown"
			},
		}

		for _, mutate := range mutations {
			f := renewal(t)
			mutate(&f)
			reject(t, f)
		}
	})

	t.Run("09_eligibility_and_payment_time", func(t *testing.T) {
		mutations := []func(*fixture){
			func(f *fixture) {
				f.request.Payment.AccountFamily = "household"
			},
			func(f *fixture) {
				f.request.Payment.BillingInterval = "annual"
			},
			func(f *fixture) {
				f.request.Payment.Currency = "usd"
			},
			func(f *fixture) {
				f.authorization.ExpiresAt = paidAt
			},
			func(f *fixture) {
				f.authorization.AuthorizedAt = now
			},
			func(f *fixture) {
				f.details.PaidAt = now.Add(time.Hour)
				f.request.Payment.PaidAt = f.details.PaidAt
			},
		}

		for _, mutate := range mutations {
			f := valid(t)
			mutate(&f)
			reject(t, f)
		}
	})

	t.Run("10_terminal_state_and_exact_replay", func(t *testing.T) {
		for _, status := range []string{
			"reserved", "coupon_created", "expired", "failed",
		} {
			f := valid(t)
			f.authorization.Status = status
			reject(t, f)
		}

		f := valid(t)
		f.authorization.Status = "paid"
		f.authorization.SubscriptionID = "sub_Test"
		f.authorization.InvoiceID = "in_Test"

		accept(t, f)

		f.authorization.InvoiceID = "in_Other"
		reject(t, f)
	})
}
