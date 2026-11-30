package bookings

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRecurringCreationHTTPValidation(t *testing.T) {
	tests := []struct {
		name           string
		body           string
		authenticated  bool
		expectedStatus int
	}{
		{
			name:           "unauthenticated",
			body:           `{}`,
			expectedStatus: http.StatusUnauthorized,
		},
		{
			name:           "invalid JSON",
			body:           `{invalid`,
			authenticated:  true,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "empty request",
			body:           `{}`,
			authenticated:  true,
			expectedStatus: http.StatusBadRequest,
		},
		{
			name:           "missing cleaner",
			body:           `{"job_id":29}`,
			authenticated:  true,
			expectedStatus: http.StatusBadRequest,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			service := &Service{}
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
							UserID: 10,
							Role:   "client",
						},
					)

					next.ServeHTTP(w, r.WithContext(ctx))
				})
			}

			router := chi.NewRouter()
			RegisterRoutes(router, handler, authMiddleware)

			request := httptest.NewRequest(
				http.MethodPost,
				"/bookings/recurring",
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
		})
	}
}
