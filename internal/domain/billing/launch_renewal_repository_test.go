package billing

import (
	"testing"
	"time"
)

func TestLaunchRenewalReservation(t *testing.T) {
	type input struct {
		requestID     string
		invoiceID     string
		productID     string
		invoiceAt     time.Time
		now           time.Time
		authorization launchRenewalAuthorization
	}

	cases := []struct {
		name    string
		mutate  func(*input)
		allowed bool
	}{
		{"valid_reservation", nil, true},

		{"missing_request",
			func(i *input) {
				i.requestID = ""
			}, false},

		{"invalid_request",
			func(i *input) {
				i.requestID = "invalid request"
			}, false},

		{"missing_invoice",
			func(i *input) {
				i.invoiceID = ""
			}, false},

		{"wrong_invoice_prefix",
			func(i *input) {
				i.invoiceID = "sub_wrong"
			}, false},

		{"wrong_product",
			func(i *input) {
				i.productID = "price_wrong"
			}, false},

		{"wrong_customer",
			func(i *input) {
				i.authorization.CustomerID = "sub_wrong"
			}, false},

		{"wrong_subscription",
			func(i *input) {
				i.authorization.SubscriptionID = "cus_wrong"
			}, false},

		{"wrong_price",
			func(i *input) {
				i.authorization.PriceID = "prod_wrong"
			}, false},

		{"missing_user",
			func(i *input) {
				i.authorization.UserID = 0
			}, false},

		{"missing_plan",
			func(i *input) {
				i.authorization.PlanID = 0
			}, false},

		{"discount_not_required",
			func(i *input) {
				i.authorization.Decision.DiscountRequired = false
			}, false},

		{"missing_invoice_time",
			func(i *input) {
				i.invoiceAt = time.Time{}
			}, false},

		{"future_invoice",
			func(i *input) {
				i.invoiceAt = i.now.Add(time.Minute)
			}, false},

		{"missing_expiry",
			func(i *input) {
				i.authorization.Decision.Authorization.DiscountEndsAt = nil
			}, false},

		{"exact_expiry",
			func(i *input) {
				i.now = *i.authorization.Decision.Authorization.DiscountEndsAt
			}, false},

		{"expired_promotion",
			func(i *input) {
				i.now = i.now.AddDate(0, 2, 0)
			}, false},

		{"incorrect_base",
			func(i *input) {
				i.authorization.Decision.Authorization.BaseAmountPence = 0
			}, false},

		{"incorrect_discount",
			func(i *input) {
				i.authorization.Decision.Authorization.DiscountAmountPence++
			}, false},

		{"incorrect_payable",
			func(i *input) {
				i.authorization.Decision.Authorization.PayableAmountPence++
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			now := time.Date(
				2027, 5, 15, 12, 0, 0, 0, time.UTC,
			)

			deadline := now.AddDate(0, 1, 0)

			i := input{
				requestID: "launch_renewal_test",
				invoiceID: "in_test",
				productID: "prod_test",
				invoiceAt: now.Add(-time.Minute),
				now:       now,
				authorization: launchRenewalAuthorization{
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
				},
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			err := validateLaunchRenewalReservation(
				i.requestID,
				i.invoiceID,
				i.productID,
				i.invoiceAt,
				i.now,
				i.authorization,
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
