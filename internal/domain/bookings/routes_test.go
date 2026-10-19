package bookings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRegisterRoutes(t *testing.T) {
	repo := &mockRepository{
		listByUserIDFn: func(
			ctx context.Context,
			userID uint,
		) ([]Booking, error) {
			return []Booking{}, nil
		},
	}

	handler := newHandlerForTest(repo)

	authMiddleware := func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			ctx := identity.WithUser(
				r.Context(),
				identity.UserIdentity{
					UserID: 5,
					Role:   "client",
				},
			)

			next.ServeHTTP(w, r.WithContext(ctx))
		})
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
	)

	recorder := httptest.NewRecorder()

	req := httptest.NewRequest(
		http.MethodGet,
		"/bookings/me",
		nil,
	)

	router.ServeHTTP(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestRegisterRoutes_NoShowRoutes(t *testing.T) {
	handler := newHandlerForTest(&mockRepository{})

	authMiddleware := func(next http.Handler) http.Handler {
		return next
	}

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		authMiddleware,
	)

	expectedRoutes := map[string]bool{
		http.MethodPost + " /bookings/{bookingID}/no-show":         false,
		http.MethodPost + " /bookings/{bookingID}/no-show/respond": false,
		http.MethodPatch + " /bookings/{bookingID}/no-show/review": false,
	}

	err := chi.Walk(
		router,
		func(
			method string,
			route string,
			handler http.Handler,
			middlewares ...func(http.Handler) http.Handler,
		) error {
			key := method + " " + route

			if _, exists := expectedRoutes[key]; exists {
				expectedRoutes[key] = true
			}

			return nil
		},
	)
	if err != nil {
		t.Fatalf("unexpected chi walk error: %v", err)
	}

	for route, registered := range expectedRoutes {
		if !registered {
			t.Fatalf(
				"expected route to be registered: %s",
				route,
			)
		}
	}
}
