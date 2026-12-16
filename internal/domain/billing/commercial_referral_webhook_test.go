package billing

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func TestCommercialReferralWebhookConnection(t *testing.T) {
	now := time.Unix(1817200000, 0).UTC()

	invoice := func(t *testing.T) *stripe.Invoice {
		t.Helper()

		raw := `{
            "id":"in_Test",
            "customer":"cus_Test",
            "currency":"gbp",
            "status":"paid",
            "billing_reason":"subscription_create",
            "created":1817199000,
            "amount_paid":899,
            "amount_due":899,
            "amount_remaining":0,
            "subtotal":899,
            "total":899,
            "status_transitions":{
                "paid_at":1817199500
            },
            "parent":{
                "type":"subscription_details",
                "subscription_details":{
                    "subscription":"sub_Test"
                }
            },
            "lines":{
                "has_more":false,
                "data":[{
                    "id":"il_Test",
                    "invoice":"in_Test",
                    "amount":899,
                    "quantity":1,
                    "currency":"gbp",
                    "pricing":{
                        "type":"price_details",
                        "price_details":{
                            "price":"price_Test"
                        }
                    },
                    "parent":{
                        "type":"subscription_item_details",
                        "subscription_item_details":{
                            "subscription":"sub_Test",
                            "subscription_item":"si_Test",
                            "proration":false
                        }
                    }
                }]
            }
        }`

		var result stripe.Invoice

		if err := json.Unmarshal(
			[]byte(raw), &result,
		); err != nil {
			t.Fatal(err)
		}

		return &result
	}

	reject := func(
		t *testing.T,
		event *stripe.Invoice,
		fresh *stripe.Invoice,
	) {
		t.Helper()

		if validateCommercialReferralInvoiceIdentity(
			event, fresh, now,
		) == nil {
			t.Fatal("invalid invoice evidence accepted")
		}
	}

	t.Run("01_paid_subscription_candidate", func(t *testing.T) {
		if !commercialReferralInvoiceCandidate(invoice(t)) {
			t.Fatal("paid subscription invoice rejected")
		}

		renewal := invoice(t)
		renewal.BillingReason = "subscription_cycle"

		if !commercialReferralInvoiceCandidate(renewal) {
			t.Fatal("paid renewal rejected")
		}
	})

	t.Run("02_unpaid_and_zero_value_exclusion", func(t *testing.T) {
		unpaid := invoice(t)
		unpaid.Status = "open"

		free := invoice(t)
		free.AmountPaid = 0

		if commercialReferralInvoiceCandidate(unpaid) ||
			commercialReferralInvoiceCandidate(free) ||
			commercialReferralInvoiceCandidate(nil) {
			t.Fatal("ineligible invoice accepted")
		}
	})

	t.Run("03_non_subscription_and_proration_exclusion", func(t *testing.T) {
		manual := invoice(t)
		manual.BillingReason = "manual"

		update := invoice(t)
		update.BillingReason = "subscription_update"

		unrelated := invoice(t)
		unrelated.Parent = nil

		for _, entry := range []*stripe.Invoice{
			manual, update, unrelated,
		} {
			if commercialReferralInvoiceCandidate(entry) {
				t.Fatal("unrelated invoice accepted")
			}
		}
	})

	t.Run("04_exact_fresh_invoice_evidence", func(t *testing.T) {
		if err := validateCommercialReferralInvoiceIdentity(
			invoice(t), invoice(t), now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("05_invoice_customer_subscription_binding", func(t *testing.T) {
		fresh := invoice(t)
		fresh.ID = "in_Other"
		reject(t, invoice(t), fresh)

		fresh = invoice(t)
		fresh.Customer.ID = "cus_Other"
		reject(t, invoice(t), fresh)

		fresh = invoice(t)
		fresh.Parent.SubscriptionDetails.Subscription.ID =
			"sub_Other"

		reject(t, invoice(t), fresh)
	})

	t.Run("06_currency_amount_and_timestamp_binding", func(t *testing.T) {
		fresh := invoice(t)
		fresh.Currency = "usd"
		reject(t, invoice(t), fresh)

		fresh = invoice(t)
		fresh.AmountPaid++
		reject(t, invoice(t), fresh)

		fresh = invoice(t)
		fresh.AmountRemaining = 1
		reject(t, invoice(t), fresh)

		fresh = invoice(t)
		fresh.StatusTransitions.PaidAt = now.Unix() + 1
		reject(t, fresh, fresh)

		fresh = invoice(t)
		fresh.StatusTransitions.PaidAt = fresh.Created - 1
		reject(t, fresh, fresh)
	})

	t.Run("07_single_plan_price_extraction", func(t *testing.T) {
		priceID, err := commercialReferralOrdinaryInvoicePrice(
			invoice(t),
		)

		if err != nil || priceID != "price_Test" {
			t.Fatalf("price=%s error=%v", priceID, err)
		}
	})

	t.Run("08_incomplete_and_unapproved_invoice_lines", func(t *testing.T) {
		entries := []*stripe.Invoice{
			invoice(t),
			invoice(t),
			invoice(t),
			invoice(t),
			invoice(t),
		}

		entries[0].Lines.HasMore = true

		entries[1].Lines.Data = append(
			entries[1].Lines.Data,
			entries[1].Lines.Data[0],
		)

		entries[2].Lines.Data[0].Quantity = 2
		entries[3].Lines.Data[0].Amount = 898
		entries[4].Subtotal = 999

		for _, entry := range entries {
			if _, err := commercialReferralOrdinaryInvoicePrice(
				entry,
			); err == nil {
				t.Fatal("unsupported invoice accepted")
			}
		}
	})

	t.Run("09_verified_billing_request_mapping", func(t *testing.T) {
		owner := commercialReferralPaymentOwner{
			UserID:          10,
			PlanID:          20,
			AccountFamily:   "solo",
			BillingInterval: "monthly",
			PriceID:         "price_Test",
			LaunchStart:     now.AddDate(0, -5, 0),
			LaunchEnabled:   true,
		}

		request, err := buildCommercialReferralBillingPayment(
			invoice(t),
			owner,
			"price_Test",
			"in_Test",
		)

		if err != nil {
			t.Fatal(err)
		}

		if request.Payment.UserID != 10 ||
			request.Payment.PlanID != 20 ||
			request.Payment.InvoiceID != "in_Test" ||
			request.Payment.CustomerID != "cus_Test" ||
			request.Payment.SubscriptionID != "sub_Test" ||
			request.Payment.AmountPaidPence != 899 ||
			request.Payment.AccountFamily != "solo" ||
			!request.PaymentHistoryVerified ||
			request.FirstPaidInvoiceID != "in_Test" {
			t.Fatal("incorrect billing request mapping")
		}

		owner.PriceID = "price_Other"

		if _, err := buildCommercialReferralBillingPayment(
			invoice(t),
			owner,
			"price_Test",
			"in_Test",
		); err == nil {
			t.Fatal("mismatched owner price accepted")
		}
	})

	t.Run("10_closed_gate_no_external_dependencies", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		if commercialReferralBillingReleased {
			t.Fatal("financial gate unexpectedly open")
		}

		service := &Service{}

		if err := service.handleCommercialReferralPaidInvoice(
			context.Background(),
			invoice(t),
		); err != nil {
			t.Fatal(err)
		}
	})
}
