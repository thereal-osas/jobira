package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

func TestCommercialReferralBillingBridge(t *testing.T) {
	now := time.Date(
		2027, 8, 1, 12, 0, 0, 0, time.UTC,
	)

	valid := commercialPaidInvoiceHistoryEntry{
		InvoiceID:       "in_First",
		CustomerID:      "cus_Owner",
		SubscriptionID:  "sub_Original",
		Currency:        "gbp",
		BillingReason:   "subscription_create",
		Paid:            true,
		AmountPaidPence: 899,
		PaidAt:          now.Add(-24 * time.Hour),
	}

	later := valid
	later.InvoiceID = "in_Later"
	later.SubscriptionID = "sub_Replacement"
	later.PaidAt = now.Add(-time.Hour)

	expect := func(
		t *testing.T,
		entries []commercialPaidInvoiceHistoryEntry,
		expected string,
	) {
		t.Helper()

		actual, err := selectCommercialFirstPaidInvoice(
			"cus_Owner", entries, now,
		)

		if err != nil || actual != expected {
			t.Fatalf(
				"expected %s, got %s, error %v",
				expected, actual, err,
			)
		}
	}

	reject := func(
		t *testing.T,
		entries []commercialPaidInvoiceHistoryEntry,
	) {
		t.Helper()

		if _, err := selectCommercialFirstPaidInvoice(
			"cus_Owner", entries, now,
		); err == nil {
			t.Fatal("invalid history accepted")
		}
	}

	t.Run("01_first_payment_selection", func(t *testing.T) {
		expect(t,
			[]commercialPaidInvoiceHistoryEntry{
				later, valid,
			},
			valid.InvoiceID,
		)

		expect(t,
			[]commercialPaidInvoiceHistoryEntry{
				valid, later,
			},
			valid.InvoiceID,
		)
	})

	t.Run("02_free_and_unpaid_invoice_exclusion", func(t *testing.T) {
		free := valid
		free.InvoiceID = "in_Free"
		free.AmountPaidPence = 0
		free.PaidAt = now.Add(-72 * time.Hour)

		unpaid := free
		unpaid.InvoiceID = "in_Unpaid"
		unpaid.AmountPaidPence = 899
		unpaid.Paid = false

		expect(t,
			[]commercialPaidInvoiceHistoryEntry{
				free, unpaid, valid,
			},
			valid.InvoiceID,
		)
	})

	t.Run("03_non_subscription_exclusion", func(t *testing.T) {
		other := valid
		other.InvoiceID = "in_Other"
		other.SubscriptionID = ""
		other.PaidAt = now.Add(-72 * time.Hour)

		expect(t,
			[]commercialPaidInvoiceHistoryEntry{
				other, valid,
			},
			valid.InvoiceID,
		)
	})

	t.Run("04_cross_customer_rejection", func(t *testing.T) {
		other := valid
		other.CustomerID = "cus_Other"

		reject(t,
			[]commercialPaidInvoiceHistoryEntry{
				valid, other,
			},
		)
	})

	t.Run("05_duplicate_invoice_binding", func(t *testing.T) {
		expect(t,
			[]commercialPaidInvoiceHistoryEntry{
				valid, valid,
			},
			valid.InvoiceID,
		)

		conflict := valid
		conflict.AmountPaidPence++

		reject(t,
			[]commercialPaidInvoiceHistoryEntry{
				valid, conflict,
			},
		)
	})

	t.Run("06_invalid_invoice_and_subscription_identity", func(t *testing.T) {
		for _, id := range []string{
			"", "cus_Invalid", "in_",
		} {
			entry := valid
			entry.InvoiceID = id

			reject(t,
				[]commercialPaidInvoiceHistoryEntry{entry},
			)
		}

		entry := valid
		entry.SubscriptionID = "price_Invalid"

		reject(t,
			[]commercialPaidInvoiceHistoryEntry{entry},
		)
	})

	t.Run("07_invalid_and_ambiguous_payment_times", func(t *testing.T) {
		entry := valid
		entry.PaidAt = time.Time{}

		reject(t,
			[]commercialPaidInvoiceHistoryEntry{entry},
		)

		entry.PaidAt = now.Add(time.Second)

		reject(t,
			[]commercialPaidInvoiceHistoryEntry{entry},
		)

		tied := later
		tied.PaidAt = valid.PaidAt

		reject(t,
			[]commercialPaidInvoiceHistoryEntry{
				valid, tied,
			},
		)
	})

	t.Run("08_historical_currency_and_subscription_changes", func(t *testing.T) {
		previous := valid
		previous.Currency = "usd"
		previous.BillingReason = "subscription_cycle"

		expect(t,
			[]commercialPaidInvoiceHistoryEntry{
				later, previous,
			},
			previous.InvoiceID,
		)
	})

	t.Run("09_closed_financial_release_gate", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("Historical disabled-gate configuration only")
		}

		if commercialReferralBillingReleased {
			t.Fatal("financial release gate unexpectedly open")
		}

		repository := &SQLRepository{}

		err := repository.ProcessCommercialReferralBillingPayment(
			context.Background(),
			referrals.CommercialBillingPayment{},
		)

		if !errors.Is(
			err, errCommercialReferralBillingNotReady,
		) {
			t.Fatalf("unexpected repository error: %v", err)
		}

		_, err = retrieveCommercialFirstPaidInvoice(
			context.Background(),
			"cus_Owner",
			"in_First",
		)

		if !errors.Is(
			err, errCommercialReferralBillingNotReady,
		) {
			t.Fatalf("unexpected retrieval error: %v", err)
		}

		reject(t, nil)
	})
}
