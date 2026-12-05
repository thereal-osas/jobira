package billing

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestLaunchRenewalExecutionLine(t *testing.T) {
	const invoiceFixture = `{
        "id":"in_renewal",
        "lines":{
            "has_more":false,
            "data":[{
                "id":"il_renewal",
                "quantity":1,
                "parent":{
                    "type":"subscription_item_details",
                    "subscription_item_details":{
                        "subscription":"sub_launch",
                        "subscription_item":"si_launch",
                        "proration":false
                    }
                },
                "pricing":{
                    "type":"price_details",
                    "price_details":{
                        "price":"price_launch"
                    }
                },
                "period":{
                    "start":1809129600,
                    "end":1811808000
                }
            }]
        }
    }`

	const subscriptionFixture = `{
        "id":"sub_launch",
        "customer":"cus_launch",
        "status":"active",
        "items":{
            "has_more":false,
            "data":[{
                "id":"si_launch",
                "quantity":1,
                "price":{"id":"price_launch"}
            }]
        }
    }`

	type input struct {
		invoice       *stripe.Invoice
		subscription  *stripe.Subscription
		authorization launchRenewalAuthorization
	}

	cases := []struct {
		name    string
		mutate  func(*input)
		allowed bool
	}{
		{"valid_line", nil, true},

		{"missing_invoice",
			func(i *input) {
				i.invoice = nil
			}, false},

		{"missing_subscription",
			func(i *input) {
				i.subscription = nil
			}, false},

		{"wrong_subscription",
			func(i *input) {
				i.subscription.ID = "sub_other"
			}, false},

		{"wrong_customer",
			func(i *input) {
				i.subscription.Customer.ID = "cus_other"
			}, false},

		{"missing_customer",
			func(i *input) {
				i.subscription.Customer = nil
			}, false},

		{"cancelled_subscription",
			func(i *input) {
				i.subscription.Status = "canceled"
			}, false},

		{"missing_items",
			func(i *input) {
				i.subscription.Items = nil
			}, false},

		{"incomplete_items",
			func(i *input) {
				i.subscription.Items.HasMore = true
			}, false},

		{"multiple_items",
			func(i *input) {
				i.subscription.Items.Data = append(
					i.subscription.Items.Data,
					i.subscription.Items.Data[0],
				)
			}, false},

		{"wrong_price",
			func(i *input) {
				i.subscription.Items.Data[0].Price.ID =
					"price_other"
			}, false},

		{"missing_price",
			func(i *input) {
				i.subscription.Items.Data[0].Price = nil
			}, false},

		{"wrong_item_quantity",
			func(i *input) {
				i.subscription.Items.Data[0].Quantity = 2
			}, false},

		{"wrong_subscription_item",
			func(i *input) {
				i.subscription.Items.Data[0].ID = "si_other"
			}, false},

		{"missing_lines",
			func(i *input) {
				i.invoice.Lines = nil
			}, false},

		{"incomplete_lines",
			func(i *input) {
				i.invoice.Lines.HasMore = true
			}, false},

		{"multiple_lines",
			func(i *input) {
				i.invoice.Lines.Data = append(
					i.invoice.Lines.Data,
					i.invoice.Lines.Data[0],
				)
			}, false},

		{"wrong_line_quantity",
			func(i *input) {
				i.invoice.Lines.Data[0].Quantity = 2
			}, false},

		{"missing_line",
			func(i *input) {
				i.invoice.Lines.Data[0] = nil
			}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var invoice stripe.Invoice
			var subscription stripe.Subscription

			if err := json.Unmarshal(
				[]byte(invoiceFixture), &invoice,
			); err != nil {
				t.Fatal(err)
			}

			if err := json.Unmarshal(
				[]byte(subscriptionFixture), &subscription,
			); err != nil {
				t.Fatal(err)
			}

			i := input{
				invoice:      &invoice,
				subscription: &subscription,
				authorization: launchRenewalAuthorization{
					UserID:         1,
					PlanID:         2,
					CustomerID:     "cus_launch",
					SubscriptionID: "sub_launch",
					PriceID:        "price_launch",
				},
			}

			if tc.mutate != nil {
				tc.mutate(&i)
			}

			err := verifyLaunchRenewalLine(
				i.invoice,
				i.subscription,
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

func TestLaunchRenewalExecutionRequestID(t *testing.T) {
	cases := []struct {
		name      string
		invoiceID string
		allowed   bool
	}{
		{"deterministic", "in_launch", true},
		{"missing_invoice", "", false},
		{"wrong_prefix", "sub_launch", false},
		{"oversized", "in_" + strings.Repeat("x", 200), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			first, err := launchRenewalRequestID(
				tc.invoiceID,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf(
					"expected allowed=%v, got %v",
					tc.allowed, err,
				)
			}

			if tc.allowed {
				second, err := launchRenewalRequestID(
					tc.invoiceID,
				)

				if err != nil ||
					first != second ||
					first != "launch-renewal-"+tc.invoiceID {
					t.Fatal("request identity is not deterministic")
				}
			}
		})
	}
}

func TestLaunchRenewalExecutionGate(t *testing.T) {
	t.Run("external_execution_blocked", func(t *testing.T) {
		service := &Service{}

		err := service.executeLaunchRenewalInvoice(
			context.Background(),
			nil,
			nil,
			launchRenewalAuthorization{},
		)

		if !errors.Is(err, ErrLaunchDiscountNotReady) {
			t.Fatalf("expected closed release gate, got %v", err)
		}
	})
}
