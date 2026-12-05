package billing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCompanySeatPurchaseHTTP(t *testing.T) {
	const requestID = "purchase_request_123456"

	type scenario struct {
		name         string
		userID       uint
		enabled      bool
		key          string
		body         string
		serviceError error
		status       string
		wantStatus   int
		wantCalls    int
	}

	cases := []scenario{
		{
			name:       "pending_purchase",
			userID:     10,
			enabled:    true,
			key:        requestID,
			body:       `{"quantity":3}`,
			status:     "submitted",
			wantStatus: http.StatusAccepted,
			wantCalls:  1,
		},
		{
			name:       "verified_paid_purchase",
			userID:     10,
			enabled:    true,
			key:        requestID,
			body:       `{"quantity":3}`,
			status:     "paid",
			wantStatus: http.StatusOK,
			wantCalls:  1,
		},
		{
			name:       "feature_disabled",
			userID:     10,
			key:        requestID,
			body:       `{"quantity":3}`,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:       "missing_idempotency_key",
			userID:     10,
			enabled:    true,
			body:       `{"quantity":3}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "client_supplied_price_rejected",
			userID:     10,
			enabled:    true,
			key:        requestID,
			body:       `{"quantity":3,"price":1}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:       "invalid_quantity",
			userID:     10,
			enabled:    true,
			key:        requestID,
			body:       `{"quantity":-1}`,
			wantStatus: http.StatusBadRequest,
		},
		{
			name:         "ineligible_owner",
			userID:       10,
			enabled:      true,
			key:          requestID,
			body:         `{"quantity":3}`,
			serviceError: ErrCompanySeatPurchaseForbidden,
			wantStatus:   http.StatusForbidden,
			wantCalls:    1,
		},
		{
			name:         "overlapping_purchase",
			userID:       10,
			enabled:      true,
			key:          requestID,
			body:         `{"quantity":3}`,
			serviceError: ErrCompanySeatPurchaseConflict,
			wantStatus:   http.StatusConflict,
			wantCalls:    1,
		},
		{
			name:         "ambiguous_stripe_failure",
			userID:       10,
			enabled:      true,
			key:          requestID,
			body:         `{"quantity":3}`,
			serviceError: errors.New("private Stripe error"),
			wantStatus:   http.StatusServiceUnavailable,
			wantCalls:    1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0

			execute := func(
				ctx context.Context,
				userID uint,
				key string,
				req CompanySeatPurchaseRequest,
			) (*CompanySeatPurchaseResult, error) {
				calls++

				if userID != tc.userID ||
					key != tc.key ||
					req.Quantity != 3 {
					t.Fatal("incorrect purchase execution arguments")
				}

				if tc.serviceError != nil {
					return nil, tc.serviceError
				}

				return &CompanySeatPurchaseResult{
					RequestID: key,
					InvoiceID: "in_company_seats",
					Quantity:  req.Quantity,
					Status:    tc.status,
				}, nil
			}

			req := httptest.NewRequest(
				http.MethodPost,
				"/billing/company/seats/purchase",
				strings.NewReader(tc.body),
			)

			if tc.key != "" {
				req.Header.Set(
					"Idempotency-Key",
					tc.key,
				)
			}

			res := httptest.NewRecorder()

			executeCompanySeatPurchaseHTTP(
				res,
				req,
				tc.userID,
				tc.enabled,
				execute,
			)

			if res.Code != tc.wantStatus {
				t.Fatalf(
					"status: got %d want %d body=%s",
					res.Code,
					tc.wantStatus,
					res.Body.String(),
				)
			}

			if calls != tc.wantCalls {
				t.Fatalf(
					"execution calls: got %d want %d",
					calls,
					tc.wantCalls,
				)
			}

			if strings.Contains(
				res.Body.String(),
				"private Stripe error",
			) {
				t.Fatal("internal Stripe error leaked")
			}
		})
	}

	t.Run("authenticated_route_registration", func(t *testing.T) {
		router := chi.NewRouter()

		handler := NewHandler(
			NewService(
				&MockRepository{},
				StripeConfig{},
				nil,
				nil,
			),
		)

		authCalls := 0

		RegisterRoutes(
			router,
			handler,
			func(next http.Handler) http.Handler {
				return http.HandlerFunc(
					func(w http.ResponseWriter, r *http.Request) {
						authCalls++
						next.ServeHTTP(w, r)
					},
				)
			},
		)

		req := httptest.NewRequest(
			http.MethodPost,
			"/billing/company/seats/purchase",
			strings.NewReader(`{"quantity":3}`),
		)

		res := httptest.NewRecorder()

		router.ServeHTTP(res, req)

		if res.Code != http.StatusUnauthorized ||
			authCalls != 1 {
			t.Fatalf(
				"authentication boundary failed: status=%d calls=%d",
				res.Code,
				authCalls,
			)
		}

		req = httptest.NewRequest(
			http.MethodGet,
			"/billing/company/seats/purchase",
			nil,
		)

		res = httptest.NewRecorder()

		router.ServeHTTP(res, req)

		if res.Code != http.StatusMethodNotAllowed {
			t.Fatalf(
				"unsupported method accepted: %d",
				res.Code,
			)
		}
	})
}
