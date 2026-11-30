package bookings

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRecurringCancellationHTTP(t *testing.T) {
	tests := []struct {
		name           string
		path           string
		body           string
		authenticated  bool
		userID         uint
		role           string
		repositoryErr  error
		expectedStatus int
	}{
		{
			name:           "unauthenticated",
			path:           "/bookings/recurring/12/cancel",
			body:           `{"reason":"schedule changed"}`,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid series ID",
			path:           "/bookings/recurring/invalid/cancel",
			body:           `{"reason":"schedule changed"}`,
			authenticated:  true,
			userID:         10,
			role:           "client",
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "missing reason",
			path:           "/bookings/recurring/12/cancel",
			body:           `{}`,
			authenticated:  true,
			userID:         10,
			role:           "client",
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "forbidden",
			path:           "/bookings/recurring/12/cancel",
			body:           `{"reason":"schedule changed"}`,
			authenticated:  true,
			userID:         99,
			role:           "client",
			repositoryErr:  ErrForbidden,
			expectedStatus: http.StatusForbidden,
		},
		{
			name:           "not found",
			path:           "/bookings/recurring/12/cancel",
			body:           `{"reason":"schedule changed"}`,
			authenticated:  true,
			userID:         10,
			role:           "client",
			repositoryErr:  ErrBookingNotFound,
			expectedStatus: http.StatusNotFound,
		},
		{
			name:           "already cancelled",
			path:           "/bookings/recurring/12/cancel",
			body:           `{"reason":"schedule changed"}`,
			authenticated:  true,
			userID:         10,
			role:           "client",
			repositoryErr:  ErrBookingConflict,
			expectedStatus: http.StatusConflict,
		},
		{
			name:           "repository failure",
			path:           "/bookings/recurring/12/cancel",
			body:           `{"reason":"schedule changed"}`,
			authenticated:  true,
			userID:         10,
			role:           "client",
			repositoryErr:  errors.New("database unavailable"),
			expectedStatus: http.StatusInternalServerError,
		},
		{
			name:           "successful cancellation",
			path:           "/bookings/recurring/12/cancel",
			body:           `{"reason":"schedule changed"}`,
			authenticated:  true,
			userID:         10,
			role:           "client",
			expectedStatus: http.StatusOK,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repositoryCalled := false

			repo := &mockRecurringCancellationRepository{
				cancelFn: func(
					ctx context.Context,
					params CancelRecurringSeriesParams,
				) (*CancelRecurringSeriesResult, error) {
					repositoryCalled = true

					if params.SeriesID != 12 ||
						params.UserID != tc.userID ||
						params.Role != tc.role ||
						params.Reason != "schedule changed" {
						t.Fatalf("unexpected cancellation parameters: %+v", params)
					}

					if tc.repositoryErr != nil {
						return nil, tc.repositoryErr
					}

					return &CancelRecurringSeriesResult{
						SeriesID:          12,
						ClientID:          10,
						CleanerID:         20,
						CancelledBookings: 2,
						Status:            "cancelled",
						Occurrences: []CancelledRecurringOccurrence{
							{BookingID: 101, PreviousStatus: "pending"},
							{BookingID: 102, PreviousStatus: "confirmed"},
						},
					}, nil
				},
			}

			service := &Service{}
			service.SetRecurringBookingCancellationRepository(repo)

			handler := NewHandler(service)

			authMiddleware := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if r.Header.Get("Authorization") != "Bearer test-token" {
						http.Error(w, "unauthorized", http.StatusUnauthorized)
						return
					}

					ctx := identity.WithUser(
						r.Context(),
						identity.UserIdentity{
							UserID: tc.userID,
							Role:   tc.role,
						},
					)

					next.ServeHTTP(w, r.WithContext(ctx))
				})
			}

			router := chi.NewRouter()
			RegisterRoutes(router, handler, authMiddleware)

			request := httptest.NewRequest(
				http.MethodPost,
				tc.path,
				strings.NewReader(tc.body),
			)

			if tc.authenticated {
				request.Header.Set("Authorization", "Bearer test-token")
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tc.expectedStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tc.expectedStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if tc.expectedStatus != http.StatusOK {
				if repositoryCalled && (tc.expectedStatus == http.StatusUnauthorized ||
					tc.expectedStatus == http.StatusBadRequest) {
					t.Fatal("repository called for invalid or unauthenticated request")
				}
				return
			}

			if !repositoryCalled {
				t.Fatal("cancellation repository was not called")
			}

			var responseBody map[string]any

			if err := json.Unmarshal(recorder.Body.Bytes(), &responseBody); err != nil {
				t.Fatalf("invalid JSON response: %v", err)
			}

			if responseBody["series_id"] != float64(12) ||
				responseBody["cancelled_bookings"] != float64(2) ||
				responseBody["status"] != "cancelled" {
				t.Fatalf("unexpected response: %+v", responseBody)
			}

			for _, field := range []string{
				"ClientID",
				"CleanerID",
				"Occurrences",
				"client_id",
				"cleaner_id",
				"occurrences",
			} {
				if _, exists := responseBody[field]; exists {
					t.Fatalf("internal field %q exposed in response", field)
				}
			}
		})
	}
}
