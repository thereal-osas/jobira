package billing

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func TestReconcileStripeCustomer_Security(t *testing.T) {
	const (
		userID     = uint(5)
		customerID = "cus_reconcile_123"
	)

	dbFailure := errors.New("simulated mapping failure")

	tests := []struct {
		name                 string
		attemptStatus        string
		attemptCustomer      string
		existingCustomer     string
		stripeOwner          string
		stripeDeleted        bool
		upsertErr            error
		expectedErr          error
		expectedStatus       string
		expectedGets         int
		reconcileVerifiedErr error
	}{
		{
			name:           "SuccessfulRecovery",
			attemptStatus:  "reconciliation_required",
			stripeOwner:    "5",
			expectedStatus: "created",
			expectedGets:   1,
		},
		{
			name:           "WrongStripeOwner",
			attemptStatus:  "reconciliation_required",
			stripeOwner:    "999",
			expectedErr:    ErrCustomerConflict,
			expectedStatus: "reconciliation_required",
			expectedGets:   1,
		},
		{
			name:           "DeletedStripeCustomer",
			attemptStatus:  "reconciliation_required",
			stripeOwner:    "5",
			stripeDeleted:  true,
			expectedErr:    ErrCustomerConflict,
			expectedStatus: "reconciliation_required",
			expectedGets:   1,
		},
		{
			name:             "ConflictingBillingMapping",
			attemptStatus:    "reconciliation_required",
			existingCustomer: "cus_someone_else",
			expectedErr:      ErrCustomerConflict,
			expectedStatus:   "reconciliation_required",
		},
		{
			name:           "CreationStillInProgress",
			attemptStatus:  "creating",
			expectedErr:    ErrCustomerCreationInProgress,
			expectedStatus: "creating",
		},
		{
			name:            "ConflictingAttemptCustomer",
			attemptStatus:   "created",
			attemptCustomer: "cus_different",
			expectedErr:     ErrCustomerConflict,
			expectedStatus:  "created",
		},
		{
			name:            "AlreadyReconciled",
			attemptStatus:   "created",
			attemptCustomer: customerID,
			stripeOwner:     "5",
			expectedStatus:  "created",
			expectedGets:    1,
		},
		{
			name:                 "MappingPersistenceFailure",
			attemptStatus:        "reconciliation_required",
			stripeOwner:          "5",
			expectedErr:          dbFailure,
			reconcileVerifiedErr: dbFailure,
			expectedStatus:       "reconciliation_required",
			expectedGets:         1,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			customerGets := 0
			customerPosts := 0

			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					if r.URL.Path != "/v1/customers/"+customerID {
						t.Errorf("unexpected Stripe path: %s", r.URL.Path)
						http.NotFound(w, r)
						return
					}

					if r.Method != http.MethodGet {
						customerPosts++
						t.Errorf("unexpected Stripe method: %s", r.Method)
						http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
						return
					}

					customerGets++
					w.Header().Set("Content-Type", "application/json")

					_, _ = fmt.Fprintf(w,
						`{"id":%q,"object":"customer","deleted":%t,"metadata":{"user_id":%q}}`,
						customerID,
						tc.stripeDeleted,
						tc.stripeOwner,
					)
				},
			))
			defer server.Close()

			originalBackend := stripe.GetBackend(stripe.APIBackend)
			testBackend := stripe.GetBackendWithConfig(
				stripe.APIBackend,
				&stripe.BackendConfig{
					HTTPClient:        server.Client(),
					URL:               stripe.String(server.URL),
					MaxNetworkRetries: stripe.Int64(0),
				},
			)
			stripe.SetBackend(stripe.APIBackend, testBackend)
			defer stripe.SetBackend(stripe.APIBackend, originalBackend)

			attempt := &BillingCustomerCreationAttempt{
				UserID: userID,
				Status: tc.attemptStatus,
			}

			if tc.attemptCustomer != "" {
				id := tc.attemptCustomer
				attempt.StripeCustomerID = &id
			}

			repo := &MockRepository{
				email:                   "test@example.com",
				customerCreationAttempt: attempt,
				upsertErr:               tc.upsertErr,
				customerErr:             ErrCustomerNotFound,
				reconcileVerifiedErr:    tc.reconcileVerifiedErr,
			}

			if tc.existingCustomer != "" {
				repo.customerErr = nil
				repo.customerID = tc.existingCustomer
			}

			service := NewService(repo, checkoutConfig(), nil, nil)

			err := service.ReconcileStripeCustomer(
				context.Background(),
				userID,
				customerID,
			)

			if tc.expectedErr != nil {
				if !errors.Is(err, tc.expectedErr) {
					t.Fatalf("expected %v, got %v", tc.expectedErr, err)
				}
			} else if err != nil {
				t.Fatalf("unexpected reconciliation error: %v", err)
			}

			if attempt.Status != tc.expectedStatus {
				t.Fatalf(
					"expected attempt status %q, got %q",
					tc.expectedStatus,
					attempt.Status,
				)
			}

			if customerGets != tc.expectedGets {
				t.Fatalf(
					"expected %d Stripe GET requests, got %d",
					tc.expectedGets,
					customerGets,
				)
			}

			if customerPosts != 0 {
				t.Fatalf("reconciliation must never create a Stripe customer")
			}

			if tc.expectedStatus == "created" &&
				attempt.StripeCustomerID != nil &&
				*attempt.StripeCustomerID != customerID &&
				tc.name != "ConflictingAttemptCustomer" {
				t.Fatalf("unexpected customer ID: %s", *attempt.StripeCustomerID)
			}
		})
	}
}
