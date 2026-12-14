package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchCheckoutActivationBinding(t *testing.T) {
	start := time.Date(
		2027, 5, 1, 0, 0, 0, 0, time.UTC,
	)

	cases := []struct {
		name    string
		mutate  func(*stripe.CheckoutSession)
		allowed bool
	}{
		{"valid_checkout", nil, true},

		{"wrong_customer",
			func(s *stripe.CheckoutSession) {
				s.Customer.ID = "cus_other"
			}, false},

		{"wrong_subscription",
			func(s *stripe.CheckoutSession) {
				s.Subscription.ID = "sub_other"
			}, false},

		{"wrong_invoice",
			func(s *stripe.CheckoutSession) {
				s.Invoice.ID = "in_other"
			}, false},

		{"missing_customer",
			func(s *stripe.CheckoutSession) {
				s.Customer = nil
			}, false},

		{"missing_subscription",
			func(s *stripe.CheckoutSession) {
				s.Subscription = nil
			}, false},

		{"missing_invoice",
			func(s *stripe.CheckoutSession) {
				s.Invoice = nil
			}, false},

		{"wrong_mode",
			func(s *stripe.CheckoutSession) {
				s.Mode = "payment"
			}, false},

		{"incomplete_checkout",
			func(s *stripe.CheckoutSession) {
				s.Status = "open"
			}, false},

		{"unpaid_checkout",
			func(s *stripe.CheckoutSession) {
				s.PaymentStatus = "unpaid"
			}, false},

		{"wrong_currency",
			func(s *stripe.CheckoutSession) {
				s.Currency = "usd"
			}, false},

		{"missing_request_id",
			func(s *stripe.CheckoutSession) {
				delete(s.Metadata, "launch_request_id")
			}, false},

		{"invalid_user_id",
			func(s *stripe.CheckoutSession) {
				s.Metadata["user_id"] = "invalid"
			}, false},

		{"invalid_plan_id",
			func(s *stripe.CheckoutSession) {
				s.Metadata["plan_id"] = "invalid"
			}, false},

		{"wrong_subtotal",
			func(s *stripe.CheckoutSession) {
				s.AmountSubtotal++
			}, false},

		{"wrong_total",
			func(s *stripe.CheckoutSession) {
				s.AmountTotal++
			}, false},

		{"wrong_discount",
			func(s *stripe.CheckoutSession) {
				s.TotalDetails.AmountDiscount++
			}, false},

		{"unexpected_tax",
			func(s *stripe.CheckoutSession) {
				s.TotalDetails.AmountTax = 1
			}, false},

		{"missing_total_details",
			func(s *stripe.CheckoutSession) {
				s.TotalDetails = nil
			}, false},

		{"invalid_session_id",
			func(s *stripe.CheckoutSession) {
				s.ID = "sub_wrong"
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			session := &stripe.CheckoutSession{
				ID:            "cs_launch",
				Mode:          "subscription",
				Status:        "complete",
				PaymentStatus: "paid",
				Currency:      "gbp",
				Customer: &stripe.Customer{
					ID: "cus_launch",
				},
				Subscription: &stripe.Subscription{
					ID: "sub_launch",
				},
				Invoice: &stripe.Invoice{
					ID: "in_launch",
				},
				Metadata: map[string]string{
					"user_id":           "1",
					"plan_id":           "2",
					"launch_request_id": "launch_test",
				},
				AmountSubtotal: 899,
				AmountTotal:    719,
				TotalDetails: &stripe.CheckoutSessionTotalDetails{
					AmountDiscount: 180,
				},
			}

			details := launchStripeInvoiceDetails{
				InvoiceID:           "in_launch",
				CustomerID:          "cus_launch",
				SubscriptionID:      "sub_launch",
				PriceID:             "price_launch",
				CouponID:            "coupon_launch",
				PeriodStart:         start,
				PeriodEnd:           start.AddDate(0, 1, 0),
				CreatedAt:           start,
				PaidAt:              start.Add(time.Minute),
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
			}

			if tc.mutate != nil {
				tc.mutate(session)
			}

			request, err := buildLaunchPaidCheckoutRequest(
				session,
				details,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed,
					err,
				)
			}

			if tc.allowed {
				if request.UserID != 1 ||
					request.PlanID != 2 ||
					request.SessionID != "cs_launch" ||
					request.Evidence.RequestID != "launch_test" ||
					request.Evidence.PriceID != "price_launch" ||
					request.Evidence.CouponID != "coupon_launch" ||
					request.Evidence.AmountPaidPence != 719 ||
					!request.PeriodStart.Equal(start) ||
					!request.PeriodEnd.Equal(start.AddDate(0, 1, 0)) {
					t.Fatalf(
						"incorrect activation request: %+v",
						request,
					)
				}
			}
		})
	}
}

func TestLaunchCheckoutActivationReleaseGate(t *testing.T) {
	t.Run("external_activation_blocked", func(t *testing.T) {
		if launchDiscountCheckoutReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		service := &Service{}

		err := service.activateLaunchPaidCheckout(
			context.Background(),
			&stripe.CheckoutSession{},
		)

		if !errors.Is(err, ErrLaunchDiscountNotReady) {
			t.Fatalf("expected closed release gate, got %v", err)
		}
	})
}
