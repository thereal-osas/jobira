package bookings

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestExistingWorkRouteAcceptance(t *testing.T) {
	cases := []struct {
		name     string
		method   string
		path     string
		expected int
	}{
		{
			"07_new_booking_restricted",
			http.MethodPost,
			"/bookings/",
			403,
		},
		{
			"08_new_recurring_restricted",
			http.MethodPost,
			"/bookings/recurring",
			403,
		},
		{
			"09_new_confirmation_restricted",
			http.MethodPatch,
			"/bookings/42/confirm",
			403,
		},
		{
			"10_existing_booking_read",
			http.MethodGet,
			"/bookings/42",
			204,
		},
		{
			"11_existing_booking_completion",
			http.MethodPatch,
			"/bookings/42/complete",
			204,
		},
		{
			"12_existing_dispute_response",
			http.MethodPost,
			"/bookings/42/no-show/respond",
			204,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ordinaryCalls := 0
			existingCalls := 0

			ordinary := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(
					w http.ResponseWriter,
					r *http.Request,
				) {
					ordinaryCalls++
					w.WriteHeader(http.StatusForbidden)
				})
			}

			existing := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(
					w http.ResponseWriter,
					r *http.Request,
				) {
					existingCalls++
					w.WriteHeader(http.StatusNoContent)
				})
			}

			router := chi.NewRouter()

			RegisterRoutesWithExistingWork(
				router,
				&Handler{},
				ordinary,
				existing,
			)

			request := httptest.NewRequest(
				tc.method, tc.path, nil,
			)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tc.expected {
				t.Fatalf(
					"expected %d, got %d",
					tc.expected, recorder.Code,
				)
			}

			if tc.expected == 403 {
				if ordinaryCalls != 1 || existingCalls != 0 {
					t.Fatal("incorrect commercial middleware")
				}
			} else {
				if existingCalls != 1 || ordinaryCalls != 0 {
					t.Fatal("incorrect existing-work middleware")
				}
			}
		})
	}
}
