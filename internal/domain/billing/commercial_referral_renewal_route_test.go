package billing

import (
	"context"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestCommercialRenewalRouteClosedGate(t *testing.T) {
	if commercialReferralBillingReleased {
		t.Skip("Historical disabled-gate configuration only")
	}

	if commercialReferralBillingReleased {
		t.Fatal("financial release gate must remain closed")
	}

	cases := []struct {
		name    string
		invoice *stripe.Invoice
	}{
		{"nil_invoice", nil},
		{"ordinary_invoice", &stripe.Invoice{
			ID: "in_ordinary",
		}},
		{"renewal_invoice", &stripe.Invoice{
			ID:            "in_renewal",
			BillingReason: "subscription_cycle",
		}},
		{"initial_subscription", &stripe.Invoice{
			ID:            "in_initial",
			BillingReason: "subscription_create",
		}},
		{"invalid_invoice_identity", &stripe.Invoice{
			ID:            "invalid",
			BillingReason: "subscription_cycle",
		}},
	}

	var service Service

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := service.handleCommercialRenewalInvoiceCreated(
				context.Background(),
				tc.invoice,
			)

			if err != nil {
				t.Fatalf("closed gate caused side effects: %v", err)
			}
		})
	}
}
