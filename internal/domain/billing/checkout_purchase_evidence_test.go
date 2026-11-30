package billing

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCheckoutPurchasePriceValidation(t *testing.T) {
	cases := []struct {
		name  string
		price string
		valid bool
	}{
		{"valid_price", "price_original", true},
		{"valid_alphanumeric", "price_ABC123", true},
		{"valid_underscore", "price_monthly_2026", true},
		{"empty", "", false},
		{"prefix_only", "price_", false},
		{"incorrect_prefix", "prod_123", false},
		{"leading_space", " price_original", false},
		{"trailing_space", "price_original ", false},
		{"newline", "price_original\n", false},
		{"invalid_character", "price_invalid!", false},
		{"maximum_length", "price_" + strings.Repeat("a", 249), true},
		{"excessive_length", "price_" + strings.Repeat("a", 250), false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := validCheckoutPurchasePrice(tc.price); got != tc.valid {
				t.Fatalf("expected %v, got %v", tc.valid, got)
			}
		})
	}
}

func TestCheckoutPurchaseEvidencePersistence(t *testing.T) {
	databaseErr := errors.New("database unavailable")

	cases := []struct {
		name            string
		modify          func(*CheckoutSessionRecord)
		nilRecord       bool
		cancelled       bool
		databaseFailure bool
		expected        error
	}{
		{
			name: "atomic_purchase_evidence",
		},
		{
			name:            "database_failure",
			databaseFailure: true,
			expected:        databaseErr,
		},
		{
			name: "missing_owner",
			modify: func(r *CheckoutSessionRecord) {
				r.UserID = 0
			},
			expected: ErrInvalidInput,
		},
		{
			name: "missing_plan",
			modify: func(r *CheckoutSessionRecord) {
				r.PlanID = 0
			},
			expected: ErrInvalidInput,
		},
		{
			name: "missing_checkout",
			modify: func(r *CheckoutSessionRecord) {
				r.StripeSessionID = ""
			},
			expected: ErrInvalidInput,
		},
		{
			name: "missing_customer",
			modify: func(r *CheckoutSessionRecord) {
				r.StripeCustomerID = ""
			},
			expected: ErrInvalidInput,
		},
		{
			name: "invalid_price",
			modify: func(r *CheckoutSessionRecord) {
				r.PurchaseStripePriceID = "invalid"
			},
			expected: ErrInvalidInput,
		},
		{
			name: "missing_price",
			modify: func(r *CheckoutSessionRecord) {
				r.PurchaseStripePriceID = ""
			},
			expected: ErrInvalidInput,
		},
		{
			name: "invalid_checkout_status",
			modify: func(r *CheckoutSessionRecord) {
				r.Status = "completed"
			},
			expected: ErrInvalidInput,
		},
		{
			name: "unexpected_subscription",
			modify: func(r *CheckoutSessionRecord) {
				r.StripeSubscriptionID = "sub_existing"
			},
			expected: ErrInvalidInput,
		},
		{
			name:      "nil_record",
			nilRecord: true,
			expected:  ErrInvalidInput,
		},
		{
			name:      "cancelled_context",
			cancelled: true,
			expected:  context.Canceled,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			record := &CheckoutSessionRecord{
				UserID:                5,
				PlanID:                2,
				StripeSessionID:       "cs_purchase",
				StripeCustomerID:      "cus_purchase",
				PurchaseStripePriceID: "price_original",
				Status:                "created",
			}

			if tc.modify != nil {
				tc.modify(record)
			}

			if tc.nilRecord {
				record = nil
			}

			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()

			if tc.cancelled {
				cancel()
			}

			if tc.expected == nil || tc.databaseFailure {
				expectation := mock.ExpectQuery(
					`(?s)INSERT INTO billing_checkout_sessions.*purchase_stripe_price_id.*RETURNING id, created_at, updated_at`,
				).WithArgs(
					5,
					2,
					"cs_purchase",
					"cus_purchase",
					"",
					"created",
					"price_original",
					sqlmock.AnyArg(),
				)

				if tc.databaseFailure {
					expectation.WillReturnError(databaseErr)
				} else {
					now := time.Now().UTC()

					expectation.WillReturnRows(
						sqlmock.NewRows([]string{
							"id", "created_at", "updated_at",
						}).AddRow(10, now, now),
					)
				}
			}

			if tc.expected == nil || tc.databaseFailure {
				err = repo.SaveCheckoutSession(ctx, record)
			} else {
				err = repo.saveCheckoutPurchaseEvidence(ctx, record)
			}

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}

			if tc.expected == nil {
				if record.ID != 10 ||
					record.CreatedAt.IsZero() ||
					record.UpdatedAt.IsZero() {
					t.Fatal("checkout evidence persistence incomplete")
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
