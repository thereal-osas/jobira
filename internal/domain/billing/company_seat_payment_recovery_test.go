package billing

import (
	"encoding/json"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestCompanySeatInvoiceRecovery(t *testing.T) {
	cases := []struct {
		name     string
		status   string
		expected string
		invalid  bool
		mutate   func(*stripe.Invoice)
	}{
		{
			name:     "open_invoice_payment_authentication",
			status:   "open",
			expected: "payment_pending",
			mutate: func(i *stripe.Invoice) {
				i.HostedInvoiceURL =
					"https://invoice.stripe.com/i/example"
			},
		},
		{
			name:     "paid_invoice_requires_webhook",
			status:   "paid",
			expected: "submitted",
		},
		{
			name:     "void_invoice_terminal_candidate",
			status:   "void",
			expected: "expired",
		},
		{
			name:     "uncollectible_invoice_retains_reservation",
			status:   "uncollectible",
			expected: "payment_pending",
		},
		{
			name:     "draft_invoice",
			status:   "draft",
			expected: "submitted",
		},
		{
			name:    "wrong_invoice",
			status:  "open",
			invalid: true,
			mutate: func(i *stripe.Invoice) {
				i.ID = "in_other"
			},
		},
		{
			name:    "wrong_customer",
			status:  "open",
			invalid: true,
			mutate: func(i *stripe.Invoice) {
				i.Customer.ID = "cus_other"
			},
		},
		{
			name:    "wrong_subscription",
			status:  "open",
			invalid: true,
			mutate: func(i *stripe.Invoice) {
				i.Parent.SubscriptionDetails.Subscription.ID =
					"sub_other"
			},
		},
		{
			name:    "paid_invoice_with_outstanding_balance",
			status:  "paid",
			invalid: true,
			mutate: func(i *stripe.Invoice) {
				i.AmountRemaining = 299
			},
		},
		{
			name:    "untrusted_payment_url",
			status:  "open",
			invalid: true,
			mutate: func(i *stripe.Invoice) {
				i.HostedInvoiceURL =
					"https://invoice.stripe.com.example.org/pay"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := &companySeatStoredPurchase{
				Record: companySeatPurchaseRecord{
					RequestID: "purchase_request_123456",
					Preparation: companySeatPurchasePreparation{
						UserID:            10,
						CustomerID:        "cus_company",
						SubscriptionID:    "sub_company",
						RequestedQuantity: 3,
					},
				},
				InvoiceID: "in_company",
				Status:    "submitted",
			}

			var invoice stripe.Invoice

			err := json.Unmarshal([]byte(`{
                "id": "in_company",
                "customer": "cus_company",
                "currency": "gbp",
                "amount_remaining": 0,
                "parent": {
                    "type": "subscription_details",
                    "subscription_details": {
                        "subscription": "sub_company"
                    }
                }
            }`), &invoice)

			if err != nil {
				t.Fatal(err)
			}

			invoice.Status = stripe.InvoiceStatus(tc.status)

			if tc.mutate != nil {
				tc.mutate(&invoice)
			}

			result, err := companySeatInvoiceRecoveryState(
				stored,
				&invoice,
			)

			if tc.invalid {
				if err == nil || result != nil {
					t.Fatal("invalid invoice accepted")
				}

				return
			}

			if err != nil || result == nil {
				t.Fatalf(
					"valid invoice rejected: %v",
					err,
				)
			}

			if result.Status != tc.expected {
				t.Fatalf(
					"status: got %s want %s",
					result.Status,
					tc.expected,
				)
			}

			if tc.name == "open_invoice_payment_authentication" &&
				result.PaymentURL != invoice.HostedInvoiceURL {
				t.Fatal("payment authentication URL missing")
			}

			if result.Status == "paid" {
				t.Fatal("recovery bypassed webhook verification")
			}
		})
	}
}
