package billing

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func launchRenewalRecoveryFixture(
	t *testing.T,
) (
	*launchRenewalReservation,
	*stripe.Invoice,
	launchRenewalAuthorization,
	time.Time,
) {
	t.Helper()

	now := time.Date(
		2027, 5, 15, 12, 0, 0, 0, time.UTC,
	)

	deadline := now.AddDate(0, 1, 0)

	authorization := launchRenewalAuthorization{
		UserID:         1,
		PlanID:         2,
		CustomerID:     "cus_test",
		SubscriptionID: "sub_test",
		PriceID:        "price_test",
		Decision: launchRenewalDecision{
			DiscountRequired: true,
			Authorization: launchInvoiceAuthorization{
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
				DiscountEndsAt:      &deadline,
			},
		},
	}

	reservation := &launchRenewalReservation{
		launchPaymentReservation: launchPaymentReservation{
			RequestID:           "launch-renewal-in_test",
			UserID:              1,
			PlanID:              2,
			CustomerID:          "cus_test",
			PriceID:             "price_test",
			ProductID:           "prod_test",
			BaseAmountPence:     899,
			DiscountAmountPence: 180,
			PayableAmountPence:  719,
			AuthorizedAt:        now.Add(-time.Minute),
			DiscountStartsAt:    now.AddDate(0, -1, 0),
			DiscountEndsAt:      deadline,
		},
		InvoiceID:      "in_test",
		SubscriptionID: "sub_test",
		Status:         "reserved",
	}

	raw := []byte(`{
        "id":"in_test",
        "customer":"cus_test",
        "parent":{
            "type":"subscription_details",
            "subscription_details":{
                "subscription":"sub_test"
            }
        },
        "billing_reason":"subscription_cycle",
        "currency":"gbp",
        "status":"draft",
        "subtotal":899,
        "total":899,
        "amount_due":899,
        "auto_advance":false
    }`)

	var invoice stripe.Invoice

	if err := json.Unmarshal(raw, &invoice); err != nil {
		t.Fatal(err)
	}

	return reservation, &invoice, authorization, now
}

func TestLaunchRenewalRecoveryBinding(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*launchRenewalReservation)
		allowed bool
	}{
		{"valid_reservation", nil, true},

		{"wrong_request", func(r *launchRenewalReservation) {
			r.RequestID = "launch_other"
		}, false},

		{"wrong_invoice", func(r *launchRenewalReservation) {
			r.InvoiceID = "in_other"
		}, false},

		{"wrong_customer", func(r *launchRenewalReservation) {
			r.CustomerID = "cus_other"
		}, false},

		{"wrong_subscription", func(r *launchRenewalReservation) {
			r.SubscriptionID = "sub_other"
		}, false},

		{"wrong_user", func(r *launchRenewalReservation) {
			r.UserID++
		}, false},

		{"wrong_plan", func(r *launchRenewalReservation) {
			r.PlanID++
		}, false},

		{"wrong_price", func(r *launchRenewalReservation) {
			r.PriceID = "price_other"
		}, false},

		{"wrong_product", func(r *launchRenewalReservation) {
			r.ProductID = "prod_other"
		}, false},

		{"wrong_base", func(r *launchRenewalReservation) {
			r.BaseAmountPence++
		}, false},

		{"wrong_discount", func(r *launchRenewalReservation) {
			r.DiscountAmountPence++
		}, false},

		{"wrong_payable", func(r *launchRenewalReservation) {
			r.PayableAmountPence++
		}, false},

		{"wrong_expiry", func(r *launchRenewalReservation) {
			r.DiscountEndsAt = r.DiscountEndsAt.Add(time.Second)
		}, false},

		{"reserved_with_coupon", func(r *launchRenewalReservation) {
			r.CouponID = "coupon_test"
		}, false},

		{"submitted_without_coupon", func(r *launchRenewalReservation) {
			r.Status = "submitted"
		}, false},

		{"expired_reservation", func(r *launchRenewalReservation) {
			r.Status = "expired"
		}, false},

		{"failed_reservation", func(r *launchRenewalReservation) {
			r.Status = "failed"
		}, false},

		{"valid_submitted", func(r *launchRenewalReservation) {
			r.Status = "submitted"
			r.CouponID = "coupon_test"
		}, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reservation, _, authorization, _ :=
				launchRenewalRecoveryFixture(t)

			if tc.mutate != nil {
				tc.mutate(reservation)
			}

			err := verifyLaunchRenewalRecoveryBinding(
				reservation,
				"launch-renewal-in_test",
				"in_test",
				"prod_test",
				authorization,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}
		})
	}
}

func TestLaunchRenewalRecoveryAction(t *testing.T) {
	type input struct {
		reservation *launchRenewalReservation
		invoice     *stripe.Invoice
		now         time.Time
	}

	cases := []struct {
		name     string
		mutate   func(*input)
		expected launchRenewalRecoveryAction
	}{
		{"resume_reserved", nil,
			launchRenewalResumeCoupon},

		{"resume_bound_coupon", func(i *input) {
			i.reservation.Status = "coupon_created"
			i.reservation.CouponID = "coupon_test"
		}, launchRenewalApplyCoupon},

		{"missing_invoice", func(i *input) {
			i.invoice = nil
		}, ""},

		{"wrong_invoice", func(i *input) {
			i.invoice.ID = "in_other"
		}, ""},

		{"wrong_customer", func(i *input) {
			i.invoice.Customer.ID = "cus_other"
		}, ""},

		{"wrong_currency", func(i *input) {
			i.invoice.Currency = "usd"
		}, ""},

		{"wrong_reason", func(i *input) {
			i.invoice.BillingReason = "manual"
		}, ""},

		{"promotion_expired", func(i *input) {
			i.now = i.reservation.DiscountEndsAt
		}, ""},

		{"coupon_bound_without_hold", func(i *input) {
			i.reservation.Status = "coupon_created"
			i.reservation.CouponID = "coupon_test"
			i.invoice.AutoAdvance = true
		}, ""},

		{"submitted_missing_discount", func(i *input) {
			i.reservation.Status = "submitted"
			i.reservation.CouponID = "coupon_test"
		}, ""},

		{"void_invoice", func(i *input) {
			i.invoice.Status = "void"
		}, ""},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reservation, invoice, authorization, now :=
				launchRenewalRecoveryFixture(t)

			i := input{
				reservation: reservation,
				invoice:     invoice,
				now:         now,
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			action, err := resolveLaunchRenewalRecoveryAction(
				i.reservation,
				i.invoice,
				authorization,
				i.now,
			)

			if tc.expected == "" {
				if err == nil {
					t.Fatal("unsafe recovery accepted")
				}
				return
			}

			if err != nil || action != tc.expected {
				t.Fatalf(
					"expected %s, got %s: %v",
					tc.expected, action, err,
				)
			}
		})
	}
}
