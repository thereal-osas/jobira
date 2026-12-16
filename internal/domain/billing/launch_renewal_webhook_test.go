package billing

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func launchRenewalWebhookFixture(
	t *testing.T,
) *stripe.Invoice {
	t.Helper()

	const fixture = `{
        "id":"in_renewal",
        "customer":"cus_launch",
        "created":1809129600,
        "billing_reason":"subscription_cycle",
        "status":"draft",
        "currency":"gbp",
        "parent":{
            "type":"subscription_details",
            "subscription_details":{
                "subscription":"sub_launch"
            }
        }
    }`

	var invoice stripe.Invoice

	if err := json.Unmarshal(
		[]byte(fixture), &invoice,
	); err != nil {
		t.Fatal(err)
	}

	return &invoice
}

func TestLaunchRenewalWebhookClassification(t *testing.T) {
	cases := []struct {
		name    string
		reason  string
		allowed bool
	}{
		{"subscription_cycle", "subscription_cycle", true},
		{"initial_checkout", "subscription_create", false},
		{"subscription_update", "subscription_update", false},
		{"manual_invoice", "manual", false},
		{"upcoming_invoice", "upcoming", false},
		{"missing_reason", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invoice := launchRenewalWebhookFixture(t)

			invoice.BillingReason =
				stripe.InvoiceBillingReason(tc.reason)

			if launchRenewalEventEligible(invoice) != tc.allowed {
				t.Fatal("incorrect renewal classification")
			}
		})
	}
}

func TestLaunchRenewalWebhookIdentity(t *testing.T) {
	cases := []struct {
		name    string
		mutate  func(*stripe.Invoice)
		allowed bool
	}{
		{"valid_identity", nil, true},

		{"missing_invoice_id",
			func(i *stripe.Invoice) {
				i.ID = ""
			}, false},

		{"wrong_invoice_prefix",
			func(i *stripe.Invoice) {
				i.ID = "sub_wrong"
			}, false},

		{"missing_customer",
			func(i *stripe.Invoice) {
				i.Customer = nil
			}, false},

		{"missing_customer_id",
			func(i *stripe.Invoice) {
				i.Customer.ID = ""
			}, false},

		{"wrong_customer_prefix",
			func(i *stripe.Invoice) {
				i.Customer.ID = "in_wrong"
			}, false},

		{"missing_parent",
			func(i *stripe.Invoice) {
				i.Parent = nil
			}, false},

		{"missing_subscription_details",
			func(i *stripe.Invoice) {
				i.Parent.SubscriptionDetails = nil
			}, false},

		{"missing_subscription",
			func(i *stripe.Invoice) {
				i.Parent.SubscriptionDetails.Subscription = nil
			}, false},

		{"missing_subscription_id",
			func(i *stripe.Invoice) {
				i.Parent.SubscriptionDetails.Subscription.ID = ""
			}, false},

		{"wrong_subscription_prefix",
			func(i *stripe.Invoice) {
				i.Parent.SubscriptionDetails.Subscription.ID =
					"cus_wrong"
			}, false},

		{"missing_created_time",
			func(i *stripe.Invoice) {
				i.Created = 0
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			invoice := launchRenewalWebhookFixture(t)

			if tc.mutate != nil {
				tc.mutate(invoice)
			}

			customerID, subscriptionID, err :=
				launchRenewalEventIdentity(invoice)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if tc.allowed &&
				(customerID != "cus_launch" ||
					subscriptionID != "sub_launch") {
				t.Fatal("incorrect bound identity")
			}
		})
	}
}

func TestLaunchRenewalWebhookGate(t *testing.T) {
	t.Run("ordinary_billing_unaffected", func(t *testing.T) {
		if launchDiscountCheckoutReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		service := &Service{}

		err := service.handleLaunchRenewalInvoiceCreated(
			context.Background(),
			launchRenewalWebhookFixture(t),
		)

		if err != nil {
			t.Fatalf("closed gate interrupted billing: %v", err)
		}
	})

	t.Run("nil_event_no_external_execution", func(t *testing.T) {
		service := &Service{}

		err := service.handleLaunchRenewalInvoiceCreated(
			context.Background(),
			nil,
		)

		if err != nil {
			t.Fatalf("closed gate attempted execution: %v", err)
		}
	})
}
