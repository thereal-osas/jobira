package billing

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

func TestCommercialReferralExecution(t *testing.T) {
	now := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)

	valid := func() *referrals.CommercialPaymentAuthorization {
		return &referrals.CommercialPaymentAuthorization{
			RequestID:           "referral-request-001",
			RewardID:            100,
			UserID:              10,
			PlanID:              20,
			Kind:                "checkout",
			CustomerID:          "cus_Test",
			PriceID:             "price_Test",
			ProductID:           "prod_Test",
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        now.Add(-time.Minute),
			ExpiresAt:           now.Add(2 * time.Hour),
			Status:              "reserved",
		}
	}

	bound := func() *referrals.CommercialPaymentAuthorization {
		a := valid()
		a.CouponID = commercialReferralCouponID(a.RequestID)
		a.Status = "coupon_created"
		return a
	}

	renewal := func() *referrals.CommercialPaymentAuthorization {
		a := bound()
		a.Kind = "renewal"
		a.SubscriptionID = "sub_Test"
		a.InvoiceID = "in_Test"
		return a
	}

	draft := func(t *testing.T) *stripe.Invoice {
		t.Helper()

		raw := `{
            "id":"in_Test",
            "customer":"cus_Test",
            "parent":{
                "type":"subscription_details",
                "subscription_details":{
                    "subscription":"sub_Test"
                }
            },
            "status":"draft",
            "billing_reason":"subscription_cycle",
            "currency":"gbp",
            "subtotal":899,
            "total":899,
            "amount_due":899,
            "amount_paid":0,
            "auto_advance":false
        }`

		invoice := new(stripe.Invoice)

		if err := json.Unmarshal([]byte(raw), invoice); err != nil {
			t.Fatal(err)
		}

		return invoice
	}

	reject := func(
		t *testing.T,
		a *referrals.CommercialPaymentAuthorization,
	) {
		t.Helper()

		if validateCommercialReferralExecution(a, now) == nil {
			t.Fatal("invalid execution authorization accepted")
		}
	}

	t.Run("01_valid_checkout_and_renewal", func(t *testing.T) {
		for _, a := range []*referrals.CommercialPaymentAuthorization{
			valid(), bound(), renewal(),
		} {
			if err := validateCommercialReferralExecution(
				a, now,
			); err != nil {
				t.Fatal(err)
			}
		}
	})

	t.Run("02_deterministic_coupon_identity", func(t *testing.T) {
		a := valid()

		first := commercialReferralCouponID(a.RequestID)
		second := commercialReferralCouponID(a.RequestID)

		if first != second ||
			first == commercialReferralCouponID("other-request") ||
			!validLaunchStripeIdentifier(first, "coupon_") {
			t.Fatal("coupon identity is not deterministic")
		}

		a = bound()
		a.CouponID = "coupon_Other"
		reject(t, a)
	})

	t.Run("03_coupon_creation_parameters", func(t *testing.T) {
		a := valid()

		params, err := buildCommercialReferralCoupon(a, now)

		if err != nil {
			t.Fatal(err)
		}

		if params.ID == nil ||
			*params.ID != commercialReferralCouponID(a.RequestID) ||
			params.AmountOff == nil ||
			*params.AmountOff != 180 ||
			params.Currency == nil ||
			*params.Currency != "gbp" ||
			params.Duration == nil ||
			*params.Duration != "once" ||
			params.MaxRedemptions == nil ||
			*params.MaxRedemptions != 1 ||
			params.RedeemBy == nil ||
			*params.RedeemBy != a.ExpiresAt.Unix() ||
			params.AppliesTo == nil ||
			len(params.AppliesTo.Products) != 1 ||
			*params.AppliesTo.Products[0] != a.ProductID {
			t.Fatal("incorrect coupon parameters")
		}
	})

	t.Run("04_exact_coupon_response", func(t *testing.T) {
		a := valid()

		raw := `{
            "id":"placeholder",
            "valid":true,
            "amount_off":180,
            "currency":"gbp",
            "duration":"once",
            "max_redemptions":1,
            "applies_to":{"products":["prod_Test"]}
        }`

		coupon := new(stripe.Coupon)

		if err := json.Unmarshal([]byte(raw), coupon); err != nil {
			t.Fatal(err)
		}

		coupon.ID = commercialReferralCouponID(a.RequestID)
		coupon.RedeemBy = a.ExpiresAt.Unix()

		if err := verifyCommercialReferralCoupon(
			coupon, a,
		); err != nil {
			t.Fatal(err)
		}

		coupon.AppliesTo.Products[0] = "prod_Other"

		if verifyCommercialReferralCoupon(coupon, a) == nil {
			t.Fatal("wrong product accepted")
		}

		coupon.AppliesTo.Products[0] = "prod_Test"
		coupon.AmountOff++

		if verifyCommercialReferralCoupon(coupon, a) == nil {
			t.Fatal("wrong discount accepted")
		}
	})

	t.Run("05_checkout_parameters", func(t *testing.T) {
		a := bound()

		params, err := buildCommercialReferralCheckoutParams(
			a,
			"https://example.test/success",
			"https://example.test/cancel",
			now,
		)

		if err != nil {
			t.Fatal(err)
		}

		if params.Customer == nil ||
			*params.Customer != a.CustomerID ||
			params.Mode == nil ||
			*params.Mode != "subscription" ||
			len(params.LineItems) != 1 ||
			*params.LineItems[0].Price != a.PriceID ||
			*params.LineItems[0].Quantity != 1 ||
			len(params.Discounts) != 1 ||
			*params.Discounts[0].Coupon != a.CouponID ||
			params.AllowPromotionCodes != nil ||
			params.ExpiresAt == nil ||
			*params.ExpiresAt >= a.ExpiresAt.Unix() ||
			params.Metadata["commercial_referral_request_id"] !=
				a.RequestID {
			t.Fatal("incorrect checkout parameters")
		}
	})

	t.Run("06_open_checkout_response", func(t *testing.T) {
		a := bound()

		raw := `{
            "id":"cs_Test",
            "url":"https://checkout.stripe.com/c/pay/test",
            "mode":"subscription",
            "status":"open",
            "customer":"cus_Test",
            "currency":"gbp",
            "amount_subtotal":899,
            "amount_total":719,
            "total_details":{
                "amount_discount":180,
                "amount_tax":0,
                "amount_shipping":0
            },
            "metadata":{
                "commercial_referral_request_id":
                    "referral-request-001"
            }
        }`

		session := new(stripe.CheckoutSession)

		if err := json.Unmarshal([]byte(raw), session); err != nil {
			t.Fatal(err)
		}

		expiresAt := now.Add(time.Hour).Unix()
		session.ExpiresAt = expiresAt

		if err := verifyCommercialReferralOpenCheckout(
			session, a, expiresAt,
		); err != nil {
			t.Fatal(err)
		}

		session.AmountTotal++

		if verifyCommercialReferralOpenCheckout(
			session, a, expiresAt,
		) == nil {
			t.Fatal("incorrect checkout amount accepted")
		}
	})

	t.Run("07_held_renewal_parameters", func(t *testing.T) {
		a := renewal()
		invoice := draft(t)

		params, err := buildCommercialReferralRenewalUpdate(
			invoice, a, now,
		)

		if err != nil {
			t.Fatal(err)
		}

		if params.AutoAdvance == nil ||
			*params.AutoAdvance ||
			len(params.Discounts) != 1 ||
			*params.Discounts[0].Coupon != a.CouponID ||
			params.Metadata["commercial_referral_request_id"] !=
				a.RequestID {
			t.Fatal("incorrect renewal parameters")
		}

		invoice.AutoAdvance = true

		if _, err := buildCommercialReferralRenewalUpdate(
			invoice, a, now,
		); err == nil {
			t.Fatal("unheld invoice accepted")
		}
	})

	t.Run("08_renewal_ownership_and_amounts", func(t *testing.T) {
		a := renewal()

		mutations := []func(*stripe.Invoice){
			func(i *stripe.Invoice) {
				i.ID = "in_Other"
			},
			func(i *stripe.Invoice) {
				i.Customer.ID = "cus_Other"
			},
			func(i *stripe.Invoice) {
				i.Parent.SubscriptionDetails.Subscription.ID =
					"sub_Other"
			},
			func(i *stripe.Invoice) {
				i.Total++
			},
			func(i *stripe.Invoice) {
				i.AmountPaid = 100
			},
			func(i *stripe.Invoice) {
				i.StartingBalance = 100
			},
		}

		for _, mutate := range mutations {
			invoice := draft(t)
			mutate(invoice)

			if validateCommercialReferralDraft(
				invoice, a,
			) == nil {
				t.Fatal("invalid renewal invoice accepted")
			}
		}
	})

	t.Run("09_expiry_state_and_amount_protection", func(t *testing.T) {
		a := valid()
		a.ExpiresAt = now
		reject(t, a)

		a = valid()
		a.DiscountAmountPence++
		reject(t, a)

		a = valid()
		a.PayableAmountPence++
		reject(t, a)

		a = valid()
		a.Status = "paid"
		reject(t, a)

		a = valid()
		a.Status = "expired"
		reject(t, a)

		a = valid()
		a.SubscriptionID = "sub_Test"
		reject(t, a)

		a = renewal()
		a.SessionID = "cs_Test"
		reject(t, a)
	})

	t.Run("10_financial_release_gate", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		if commercialReferralBillingReleased {
			t.Fatal("financial release gate opened prematurely")
		}

		service := new(Service)
		ctx := context.Background()

		if _, err := service.executeCommercialReferralCheckout(
			ctx, valid(), "", "",
		); err != errCommercialReferralBillingNotReady {
			t.Fatal("checkout release gate not enforced")
		}

		if err := service.executeCommercialReferralRenewal(
			ctx, nil, nil, renewal(),
		); err != errCommercialReferralBillingNotReady {
			t.Fatal("renewal release gate not enforced")
		}

		if err := ensureCommercialReferralCoupon(
			ctx, nil, valid(),
		); err != errCommercialReferralBillingNotReady {
			t.Fatal("coupon release gate not enforced")
		}
	})
}
