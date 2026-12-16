package billing

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
)

func TestCommercialReferralReconciliation(t *testing.T) {
	now := time.Date(2027, 7, 1, 12, 0, 0, 0, time.UTC)

	type input struct {
		a       *referrals.CommercialPaymentAuthorization
		coupon  *stripe.Coupon
		session *stripe.CheckoutSession
		invoice *stripe.Invoice
	}

	valid := func(t *testing.T, kind string) input {
		t.Helper()

		a := &referrals.CommercialPaymentAuthorization{
			UserID:              10,
			RewardID:            20,
			PlanID:              30,
			RequestID:           "recovery-request-001",
			Kind:                kind,
			CustomerID:          "cus_Test",
			PriceID:             "price_Test",
			ProductID:           "prod_Test",
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        now.Add(-2 * time.Hour),
			ExpiresAt:           now.Add(-time.Hour),
			Status:              "submitted",
		}

		a.CouponID = commercialReferralCouponID(a.RequestID)

		coupon := new(stripe.Coupon)

		rawCoupon := `{
            "valid":false,
            "amount_off":180,
            "currency":"gbp",
            "duration":"once",
            "max_redemptions":1,
            "applies_to":{"products":["prod_Test"]}
        }`

		if err := json.Unmarshal(
			[]byte(rawCoupon), coupon,
		); err != nil {
			t.Fatal(err)
		}

		coupon.ID = a.CouponID
		coupon.RedeemBy = a.ExpiresAt.Unix()

		i := input{a: a, coupon: coupon}

		if kind == "checkout" {
			a.SessionID = "cs_Test"

			raw := `{
                "id":"cs_Test",
                "customer":"cus_Test",
                "mode":"subscription",
                "status":"expired",
                "payment_status":"unpaid",
                "currency":"gbp",
                "amount_subtotal":899,
                "amount_total":719,
                "total_details":{
                    "amount_discount":180,
                    "amount_tax":0,
                    "amount_shipping":0
                },
                "metadata":{
                    "commercial_referral_request_id":"recovery-request-001"
                }
            }`

			i.session = new(stripe.CheckoutSession)

			if err := json.Unmarshal(
				[]byte(raw), i.session,
			); err != nil {
				t.Fatal(err)
			}

			i.session.ExpiresAt = a.ExpiresAt.Unix()
		} else {
			a.SubscriptionID = "sub_Test"
			a.InvoiceID = "in_Test"

			raw := `{
                "id":"in_Test",
                "customer":"cus_Test",
                "status":"void",
                "billing_reason":"subscription_cycle",
                "currency":"gbp",
                "subtotal":899,
                "total":719,
                "amount_paid":0,
                "amount_remaining":0,
                "auto_advance":false,
                "parent":{
                    "type":"subscription_details",
                    "subscription_details":{
                        "subscription":"sub_Test"
                    }
                },
                "metadata":{
                    "commercial_referral_request_id":"recovery-request-001"
                },
                "discounts":[{
                    "id":"di_Test",
                    "source":{
                        "type":"coupon",
                        "coupon":{"id":"placeholder"}
                    }
                }]
            }`

			i.invoice = new(stripe.Invoice)

			if err := json.Unmarshal(
				[]byte(raw), i.invoice,
			); err != nil {
				t.Fatal(err)
			}

			i.invoice.Discounts[0].Source.Coupon.ID = a.CouponID
		}

		return i
	}

	cases := []struct {
		name    string
		kind    string
		mutate  func(*input)
		allowed bool
	}{
		{"01_expired_unpaid_checkout", "checkout", nil, true},

		{"02_void_unpaid_renewal", "renewal", nil, true},

		{"03_open_checkout", "checkout", func(i *input) {
			i.session.Status = "open"
		}, false},

		{"04_paid_checkout", "checkout", func(i *input) {
			i.session.PaymentStatus = "paid"
		}, false},

		{"05_open_renewal", "renewal", func(i *input) {
			i.invoice.Status = "open"
		}, false},

		{"06_partially_paid_invoice", "renewal", func(i *input) {
			i.invoice.AmountPaid = 100
		}, false},

		{"07_usable_coupon", "checkout", func(i *input) {
			i.coupon.Valid = true
		}, false},

		{"08_wrong_customer", "renewal", func(i *input) {
			i.invoice.Customer.ID = "cus_Other"
		}, false},

		{"09_missing_stripe_evidence", "checkout", func(i *input) {
			i.session = nil
		}, false},

		{"10_unbound_checkout", "checkout", func(i *input) {
			i.a.Status = "coupon_created"
			i.a.SessionID = ""
		}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			i := valid(t, tc.kind)

			if _, err := buildCommercialReferralRecoveryEvidence(
				i.a, i.coupon, i.session, i.invoice, now,
			); err != nil {
				t.Fatalf("valid baseline rejected: %v", err)
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			evidence, err := buildCommercialReferralRecoveryEvidence(
				i.a, i.coupon, i.session, i.invoice, now,
			)

			if tc.allowed {
				if err != nil ||
					!evidence.StripeVerified ||
					!evidence.PaymentImpossible ||
					!evidence.CouponUnusable ||
					evidence.UserID != i.a.UserID ||
					evidence.RewardID != i.a.RewardID ||
					evidence.RequestID != i.a.RequestID ||
					evidence.CouponID != i.a.CouponID ||
					evidence.SessionID != i.a.SessionID ||
					evidence.InvoiceID != i.a.InvoiceID ||
					evidence.SubscriptionID != i.a.SubscriptionID ||
					evidence.CustomerID != i.a.CustomerID ||
					!evidence.VerifiedAt.Equal(now) {
					t.Fatalf("incorrect recovery evidence: %v", err)
				}
			} else if err == nil ||
				evidence.StripeVerified ||
				evidence.PaymentImpossible ||
				evidence.CouponUnusable {
				t.Fatal("unsafe recovery evidence accepted")
			}
		})
	}
}

func TestCommercialReferralReconciliationReleaseGate(t *testing.T) {
	if commercialReferralBillingReleased {
		t.Skip("Historical disabled-gate configuration only")
	}

	if commercialReferralBillingReleased {
		t.Fatal("financial release gate opened prematurely")
	}

	service := new(Service)

	err := service.reconcileCommercialReferralRecovery(
		context.Background(), 10, "recovery-request-001",
	)

	if !errors.Is(err, errCommercialReferralBillingNotReady) {
		t.Fatalf("reconciliation gate not enforced: %v", err)
	}
}
