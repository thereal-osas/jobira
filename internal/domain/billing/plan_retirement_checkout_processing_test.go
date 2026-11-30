package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

type retirementCheckoutStoreMock struct {
	records []retirementCheckoutRecord

	listErr error
	markErr error

	listedPlan uint
	marked     []string
}

func (m *retirementCheckoutStoreMock) listRetirementCheckouts(
	ctx context.Context,
	planID uint,
) ([]retirementCheckoutRecord, error) {
	m.listedPlan = planID

	return m.records, m.listErr
}

func (m *retirementCheckoutStoreMock) MarkCheckoutSessionExpired(
	ctx context.Context,
	sessionID string,
) error {
	m.marked = append(m.marked, sessionID)

	return m.markErr
}

func TestRetirementCheckoutProcessingSecurity(t *testing.T) {
	const planID uint = 42
	const sessionID = "cs_processing_test"
	const customerID = "cus_processing_test"

	failure := errors.New("temporary failure")

	record := retirementCheckoutRecord{
		SessionID:  sessionID,
		CustomerID: customerID,
	}

	makeSession := func(
		status string,
	) *stripe.CheckoutSession {
		return &stripe.CheckoutSession{
			ID: sessionID,
			Customer: &stripe.Customer{
				ID: customerID,
			},
			Status: stripe.CheckoutSessionStatus(status),
			Mode:   stripe.CheckoutSessionMode("subscription"),
		}
	}

	cases := []struct {
		name    string
		records []retirementCheckoutRecord

		retrieved *stripe.CheckoutSession
		expired   *stripe.CheckoutSession

		listErr   error
		markErr   error
		stripeErr error
		wantErr   error

		wantMarks int
		wantGets  int
	}{
		{
			name: "no_outstanding_checkouts",
		},
		{
			name:      "successful_expiration",
			records:   []retirementCheckoutRecord{record},
			retrieved: makeSession("open"),
			expired:   makeSession("expired"),
			wantMarks: 1,
			wantGets:  1,
		},
		{
			name:      "already_expired_retry",
			records:   []retirementCheckoutRecord{record},
			retrieved: makeSession("expired"),
			wantMarks: 1,
			wantGets:  1,
		},
		{
			name:      "completed_checkout_not_marked_expired",
			records:   []retirementCheckoutRecord{record},
			retrieved: makeSession("complete"),
			wantErr:   ErrRetirementCheckoutCompleted,
			wantGets:  1,
		},
		{
			name:    "database_discovery_failure",
			listErr: failure,
			wantErr: failure,
		},
		{
			name:      "stripe_failure_not_persisted",
			records:   []retirementCheckoutRecord{record},
			stripeErr: failure,
			wantErr:   failure,
			wantGets:  1,
		},
		{
			name:      "database_persistence_failure",
			records:   []retirementCheckoutRecord{record},
			retrieved: makeSession("expired"),
			markErr:   failure,
			wantErr:   failure,
			wantMarks: 1,
			wantGets:  1,
		},
		{
			name: "partial_failure_preserves_valid_processing",
			records: []retirementCheckoutRecord{
				{
					SessionID:  "invalid",
					CustomerID: customerID,
				},
				record,
			},
			retrieved: makeSession("expired"),
			wantErr:   ErrRetirementCheckoutConfirmation,
			wantMarks: 1,
			wantGets:  1,
		},
		{
			name: "missing_customer_not_expired",
			records: []retirementCheckoutRecord{
				{
					SessionID: sessionID,
				},
			},
			wantErr: ErrRetirementCheckoutConfirmation,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &retirementCheckoutStoreMock{
				records: tc.records,
				listErr: tc.listErr,
				markErr: tc.markErr,
			}

			client := &retirementCheckoutMock{
				retrieved: tc.retrieved,
				expired:   tc.expired,
				getErr:    tc.stripeErr,
			}

			err := processRetirementCheckouts(
				context.Background(),
				store,
				client,
				planID,
			)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v",
					err, tc.wantErr)
			}

			if store.listedPlan != planID {
				t.Fatal("incorrect plan discovery")
			}

			if len(store.marked) != tc.wantMarks {
				t.Fatalf("marks: %d, want %d",
					len(store.marked), tc.wantMarks)
			}

			if client.getCalls != tc.wantGets {
				t.Fatalf("retrievals: %d, want %d",
					client.getCalls, tc.wantGets)
			}

			for _, marked := range store.marked {
				if marked != sessionID {
					t.Fatal("incorrect checkout marked")
				}
			}
		})
	}

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)

		cancel()

		store := &retirementCheckoutStoreMock{}
		client := &retirementCheckoutMock{}

		err := processRetirementCheckouts(
			ctx, store, client, planID,
		)

		if !errors.Is(err, context.Canceled) ||
			store.listedPlan != 0 ||
			client.getCalls != 0 {
			t.Fatal("cancelled processing reached dependencies")
		}
	})
}
