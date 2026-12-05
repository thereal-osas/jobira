package billing

import (
	"errors"
	"testing"
	"time"
)

func TestCompanySeatPurchaseRetryPolicy(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)

	cases := []struct {
		name   string
		valid  bool
		mutate func(*companySeatStoredPurchase)
	}{
		{
			name:  "prepared_purchase_retry",
			valid: true,
		},
		{
			name:  "submitted_invoice_recovery",
			valid: true,
			mutate: func(p *companySeatStoredPurchase) {
				p.Status = "submitted"
				p.InvoiceID = "in_existing"
			},
		},
		{
			name:  "pending_payment_recovery",
			valid: true,
			mutate: func(p *companySeatStoredPurchase) {
				p.Status = "payment_pending"
				p.InvoiceID = "in_existing"
			},
		},
		{
			name:  "paid_purchase_recovery",
			valid: true,
			mutate: func(p *companySeatStoredPurchase) {
				p.Status = "paid"
				p.InvoiceID = "in_existing"
			},
		},
		{
			name: "different_owner",
			mutate: func(p *companySeatStoredPurchase) {
				p.Record.Preparation.UserID = 99
			},
		},
		{
			name: "changed_quantity",
			mutate: func(p *companySeatStoredPurchase) {
				p.Record.Preparation.RequestedQuantity = 8
			},
		},
		{
			name: "expired_idempotency_window",
			mutate: func(p *companySeatStoredPurchase) {
				p.Record.ProrationAt = now.Add(-23 * time.Hour)
			},
		},
		{
			name: "expired_subscription_period",
			mutate: func(p *companySeatStoredPurchase) {
				p.Record.Preparation.PeriodEnd = now
			},
		},
		{
			name:  "expired_purchase_recovery",
			valid: true,
			mutate: func(p *companySeatStoredPurchase) {
				p.Status = "expired"
				p.InvoiceID = "in_expired"
			},
		},
		{
			name: "submitted_without_invoice_rejected",
			mutate: func(p *companySeatStoredPurchase) {
				p.Status = "submitted"
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			stored := &companySeatStoredPurchase{
				Record: companySeatPurchaseRecord{
					RequestID:   "purchase_request_123456",
					ProrationAt: now.Add(-time.Minute),
					Preparation: companySeatPurchasePreparation{
						UserID:            10,
						PlanID:            20,
						CustomerID:        "cus_company",
						SubscriptionID:    "sub_company",
						SeatPriceID:       "price_seat",
						Interval:          "monthly",
						RequestedQuantity: 3,
						UnitAmountPence:   299,
						PeriodEnd:         now.AddDate(0, 0, 15),
					},
				},
				Status: "prepared",
			}

			if tc.mutate != nil {
				tc.mutate(stored)
			}

			err := companySeatPurchaseRetryAllowed(
				stored,
				10,
				3,
				now,
			)

			if tc.valid {
				if err != nil {
					t.Fatal(err)
				}

				response := companySeatPurchaseResponse(stored)

				if response.RequestID != stored.Record.RequestID ||
					response.InvoiceID != stored.InvoiceID ||
					response.Quantity != 3 ||
					response.Status != stored.Status {
					t.Fatalf(
						"incorrect purchase response: %+v",
						response,
					)
				}

				return
			}

			if !errors.Is(
				err,
				ErrCompanySeatPurchaseConflict,
			) {
				t.Fatalf(
					"expected purchase conflict, got %v",
					err,
				)
			}
		})
	}
}
