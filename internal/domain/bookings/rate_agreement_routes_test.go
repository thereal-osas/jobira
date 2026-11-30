package bookings

import (
	"context"
	"github.com/go-chi/chi/v5"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRateAgreementRoutes_Authentication(t *testing.T) {
	agreement := &RateAgreement{
		ID:            1,
		BookingID:     10,
		AmountPence:   1500,
		Currency:      CurrencyGBP,
		RateType:      RateTypeHourly,
		PaymentMethod: PaymentMethodCash,
		Version:       1,
	}

	repo := &mockRateAgreementRepository{
		getFn: func(
			_ context.Context,
			bookingID uint,
		) (*RateAgreement, error) {
			if bookingID != 10 {
				t.Fatalf("unexpected booking ID: %d", bookingID)
			}
			return agreement, nil
		},
		upsertFn: func(
			_ context.Context,
			bookingID, userID uint,
			version int,
			req UpsertRateAgreementRequest,
		) (*RateAgreement, error) {
			if bookingID != 10 || userID != 20 || version != 0 {
				t.Fatal("incorrect rate agreement update arguments")
			}
			if req.AmountPence != 1500 ||
				req.PaymentMethod != PaymentMethodCash {
				t.Fatal("incorrect rate agreement payload")
			}
			return agreement, nil
		},
		approveFn: func(
			_ context.Context,
			bookingID, userID uint,
			version int,
		) (*RateAgreement, error) {
			if bookingID != 10 || userID != 20 || version != 1 {
				t.Fatal("incorrect rate agreement approval arguments")
			}
			return agreement, nil
		},
	}

	handler := NewHandler(newRateAgreementTestService(
		"pending",
		repo,
	))

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Header.Get("Authorization") != "Bearer test-token" {
				http.Error(w, "unauthorized", http.StatusUnauthorized)
				return
			}

			next.ServeHTTP(w, requestWithUser(r, 20, "client"))
		})
	}

	router := chi.NewRouter()
	RegisterRoutes(router, handler, authMiddleware)

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{
			name:   "get agreement",
			method: http.MethodGet,
			path:   "/bookings/10/rate-agreement",
		},
		{
			name:   "update agreement",
			method: http.MethodPut,
			path:   "/bookings/10/rate-agreement",
			body: `{
"expected_version":0,
"amount_pence":1500,
"currency":"GBP",
"rate_type":"hourly",
"payment_method":"cash"
}`,
		},
		{
			name:   "approve agreement",
			method: http.MethodPost,
			path:   "/bookings/10/rate-agreement/approve",
			body:   `{"expected_version":1}`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Run("without token", func(t *testing.T) {
				req := httptest.NewRequest(
					tc.method,
					tc.path,
					strings.NewReader(tc.body),
				)

				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				if rec.Code != http.StatusUnauthorized {
					t.Fatalf(
						"expected 401, got %d: %s",
						rec.Code,
						rec.Body.String(),
					)
				}
			})

			t.Run("with token", func(t *testing.T) {
				req := httptest.NewRequest(
					tc.method,
					tc.path,
					strings.NewReader(tc.body),
				)
				req.Header.Set(
					"Authorization",
					"Bearer test-token",
				)

				rec := httptest.NewRecorder()
				router.ServeHTTP(rec, req)

				if rec.Code != http.StatusOK {
					t.Fatalf(
						"expected 200 for %s %s",
						tc.method,
						tc.path,
					)
				}

				if rec.Code == http.StatusUnauthorized {
					t.Fatalf(
						"authenticated request rejected: %s",
						rec.Body.String(),
					)
				}
			})
		})
	}
}
