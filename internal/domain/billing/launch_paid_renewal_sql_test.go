package billing

import (
	"testing"
	"time"
)

func launchPaidRenewalFixture() (
	launchPaidRenewalRequest,
	launchStoredInvoiceAuthorization,
) {
	created := time.Date(
		2027, 5, 15, 12, 0, 0, 0, time.UTC,
	)

	evidence := launchPaidInvoiceEvidence{
		RequestID:            "launch-renewal-in_test",
		CustomerID:           "cus_test",
		SubscriptionID:       "sub_test",
		InvoiceID:            "in_test",
		PriceID:              "price_test",
		CouponID:             "coupon_test",
		Currency:             "gbp",
		Paid:                 true,
		CompleteLines:        true,
		Quantity:             1,
		SubtotalPence:        899,
		DiscountPence:        180,
		TotalPence:           719,
		AmountPaidPence:      719,
		AmountRemainingPence: 0,
		TaxPence:             0,
		InvoiceCreatedAt:     created,
		PaidAt:               created.Add(2 * time.Minute),
	}

	request := launchPaidRenewalRequest{
		UserID:      1,
		PlanID:      2,
		PeriodStart: created,
		PeriodEnd:   created.AddDate(0, 1, 0),
		Evidence:    evidence,
	}

	stored := launchStoredInvoiceAuthorization{
		RequestID:           evidence.RequestID,
		CustomerID:          evidence.CustomerID,
		SubscriptionID:      evidence.SubscriptionID,
		InvoiceID:           evidence.InvoiceID,
		PriceID:             evidence.PriceID,
		CouponID:            evidence.CouponID,
		BaseAmountPence:     899,
		DiscountAmountPence: 180,
		PayableAmountPence:  719,
		AuthorizedAt:        created.Add(time.Minute),
		DiscountStartsAt:    created.AddDate(0, -1, 0),
		DiscountEndsAt:      created.AddDate(0, 1, 0),
		Status:              "submitted",
	}

	return request, stored
}

func TestLaunchPaidRenewalRequest(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*launchPaidRenewalRequest)
		allowed bool
	}{
		{"valid_request", nil, true},

		{"wrong_request_id",
			func(r *launchPaidRenewalRequest) {
				r.Evidence.RequestID = "launch_other"
			}, false},

		{"missing_user",
			func(r *launchPaidRenewalRequest) {
				r.UserID = 0
			}, false},

		{"missing_plan",
			func(r *launchPaidRenewalRequest) {
				r.PlanID = 0
			}, false},

		{"missing_period",
			func(r *launchPaidRenewalRequest) {
				r.PeriodStart = time.Time{}
			}, false},

		{"reversed_period",
			func(r *launchPaidRenewalRequest) {
				r.PeriodEnd = r.PeriodStart.Add(-time.Hour)
			}, false},

		{"wrong_customer",
			func(r *launchPaidRenewalRequest) {
				r.Evidence.CustomerID = "sub_test"
			}, false},

		{"wrong_subscription",
			func(r *launchPaidRenewalRequest) {
				r.Evidence.SubscriptionID = "cus_test"
			}, false},

		{"wrong_price",
			func(r *launchPaidRenewalRequest) {
				r.Evidence.PriceID = "prod_test"
			}, false},

		{"missing_coupon",
			func(r *launchPaidRenewalRequest) {
				r.Evidence.CouponID = ""
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, _ := launchPaidRenewalFixture()

			if tc.mutate != nil {
				tc.mutate(&request)
			}

			err := validateLaunchPaidRenewalRequest(
				request,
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

func TestLaunchPaidRenewalEvidence(t *testing.T) {
	type input struct {
		stored   launchStoredInvoiceAuthorization
		evidence launchPaidInvoiceEvidence
	}

	cases := []struct {
		name    string
		mutate  func(*input)
		allowed bool
	}{
		{"valid_renewal", nil, true},

		{"duplicate_paid",
			func(i *input) {
				i.stored.Status = "paid"
			}, true},

		{"unsubmitted_reservation",
			func(i *input) {
				i.stored.Status = "reserved"
			}, false},

		{"wrong_invoice",
			func(i *input) {
				i.evidence.InvoiceID = "in_other"
			}, false},

		{"wrong_customer",
			func(i *input) {
				i.evidence.CustomerID = "cus_other"
			}, false},

		{"wrong_subscription",
			func(i *input) {
				i.evidence.SubscriptionID = "sub_other"
			}, false},

		{"wrong_coupon",
			func(i *input) {
				i.evidence.CouponID = "coupon_other"
			}, false},

		{"wrong_price",
			func(i *input) {
				i.evidence.PriceID = "price_other"
			}, false},

		{"incorrect_discount",
			func(i *input) {
				i.evidence.DiscountPence++
			}, false},

		{"incorrect_payment",
			func(i *input) {
				i.evidence.AmountPaidPence--
			}, false},

		{"unpaid_invoice",
			func(i *input) {
				i.evidence.Paid = false
			}, false},

		{"paid_before_authorization",
			func(i *input) {
				i.evidence.PaidAt =
					i.stored.AuthorizedAt.Add(-time.Second)
			}, false},

		{"stripe_second_precision",
			func(i *input) {
				i.evidence.PaidAt = i.stored.AuthorizedAt
				i.stored.AuthorizedAt =
					i.stored.AuthorizedAt.Add(time.Millisecond)
			}, true},

		{"invoice_before_promotion",
			func(i *input) {
				i.evidence.InvoiceCreatedAt =
					i.stored.DiscountStartsAt.Add(-time.Second)
			}, false},

		{"payment_at_expiry",
			func(i *input) {
				i.evidence.PaidAt =
					i.stored.DiscountEndsAt
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			request, stored := launchPaidRenewalFixture()

			i := input{
				stored:   stored,
				evidence: request.Evidence,
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			err := verifyLaunchPaidRenewalEvidence(
				i.stored,
				i.evidence,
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
