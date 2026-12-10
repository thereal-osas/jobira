package billing

import (
	"testing"
	"time"
)

func TestLaunchPaidInvoiceEvidence(t *testing.T) {
	start := time.Date(
		2027, 5, 1, 0, 0, 0, 0, time.UTC,
	)

	end := start.AddDate(0, 2, 0)
	authorized := start.Add(time.Hour)
	created := authorized.Add(time.Second)
	paid := created.Add(time.Minute)

	cases := []struct {
		name   string
		mutate func(
			*launchStoredInvoiceAuthorization,
			*launchPaidInvoiceEvidence,
		)
		allowed bool
	}{
		{"valid_payment", nil, true},

		{"valid_duplicate",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.Status = "paid"
				s.InvoiceID = e.InvoiceID
				s.SubscriptionID = e.SubscriptionID
			}, true},

		{"reserved_not_payable",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.Status = "reserved"
			}, false},

		{"expired_not_payable",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.Status = "expired"
			}, false},

		{"failed_not_payable",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.Status = "failed"
			}, false},

		{"wrong_request",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.RequestID = "other"
			}, false},

		{"wrong_customer",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.CustomerID = "cus_other"
			}, false},

		{"missing_subscription",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.SubscriptionID = ""
			}, false},

		{"wrong_subscription",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.SubscriptionID = "sub_other"
			}, false},

		{"missing_invoice",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.InvoiceID = ""
			}, false},

		{"wrong_invoice",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.InvoiceID = "in_other"
			}, false},

		{"wrong_price",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.PriceID = "price_other"
			}, false},

		{"wrong_coupon",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.CouponID = "coupon_other"
			}, false},

		{"wrong_currency",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.Currency = "usd"
			}, false},

		{"unpaid_invoice",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.Paid = false
			}, false},

		{"incomplete_lines",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.CompleteLines = false
			}, false},

		{"wrong_quantity",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.Quantity = 2
			}, false},

		{"wrong_subtotal",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.SubtotalPence++
			}, false},

		{"wrong_discount",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.DiscountPence++
			}, false},

		{"wrong_total",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.TotalPence++
			}, false},

		{"underpayment",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.AmountPaidPence--
			}, false},

		{"overpayment",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.AmountPaidPence++
			}, false},

		{"outstanding_balance",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.AmountRemainingPence = 1
			}, false},

		{"unexpected_tax",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.TaxPence = 1
			}, false},

		{"invoice_before_authorization",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.InvoiceCreatedAt =
					s.AuthorizedAt.Add(-time.Second)
			}, false},

		{"invoice_at_deadline",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.InvoiceCreatedAt = s.DiscountEndsAt
				e.PaidAt = s.DiscountEndsAt
			}, false},

		{"payment_before_invoice",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.PaidAt =
					e.InvoiceCreatedAt.Add(-time.Second)
			}, false},

		{"payment_at_deadline",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				e.PaidAt = s.DiscountEndsAt
			}, false},

		{"incorrect_stored_discount",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.DiscountAmountPence = 181
				s.PayableAmountPence = 718
				e.DiscountPence = 181
				e.TotalPence = 718
				e.AmountPaidPence = 718
			}, false},

		{"unbound_paid_record",
			func(s *launchStoredInvoiceAuthorization,
				e *launchPaidInvoiceEvidence) {
				s.Status = "paid"
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := launchStoredInvoiceAuthorization{
				RequestID:           "launch_test",
				CustomerID:          "cus_test",
				PriceID:             "price_test",
				CouponID:            "coupon_test",
				BaseAmountPence:     899,
				DiscountAmountPence: 180,
				PayableAmountPence:  719,
				AuthorizedAt:        authorized,
				DiscountStartsAt:    start,
				DiscountEndsAt:      end,
				Status:              "submitted",
			}

			evidence := launchPaidInvoiceEvidence{
				RequestID:        "launch_test",
				CustomerID:       "cus_test",
				SubscriptionID:   "sub_test",
				InvoiceID:        "in_test",
				PriceID:          "price_test",
				CouponID:         "coupon_test",
				Currency:         "gbp",
				Paid:             true,
				CompleteLines:    true,
				Quantity:         1,
				SubtotalPence:    899,
				DiscountPence:    180,
				TotalPence:       719,
				AmountPaidPence:  719,
				InvoiceCreatedAt: created,
				PaidAt:           paid,
			}

			if tc.mutate != nil {
				tc.mutate(&stored, &evidence)
			}

			err := verifyLaunchPaidInvoice(
				stored,
				evidence,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed,
					err,
				)
			}
		})
	}
}
