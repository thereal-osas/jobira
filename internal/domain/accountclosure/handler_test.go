package accountclosure

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type closureHTTPRepository struct {
	calls  int
	userID uint
	state  State
	err    error
}

func (m *closureHTTPRepository) Request(
	ctx context.Context,
	userID uint,
) (State, error) {
	m.calls++
	m.userID = userID
	return m.state, m.err
}

func TestProtectedClosureHTTP(t *testing.T) {
	cases := []struct {
		name   string
		actor  uint
		state  State
		err    error
		status int
		calls  int
	}{
		{"authenticated_request", 10, StateClosing, nil, 202, 1},
		{"unauthenticated_denied", 0, "", nil, 401, 0},
		{"missing_account", 10, "", ErrAccountNotFound, 404, 1},
		{"invalid_state", 10, "", ErrInvalidState, 409, 1},
		{"database_failure", 10, "", errors.New("private database error"), 500, 1},
		{"existing_closure", 10, StateClosing, nil, 202, 1},
		{"closed_state_preserved", 10, StateClosed, nil, 202, 1},
		{"foreign_identity_ignored", 20, StateClosing, nil, 202, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &closureHTTPRepository{
				state: tc.state,
				err:   tc.err,
			}

			handler := NewHandler(repo)
			router := chi.NewRouter()

			auth := func(next http.Handler) http.Handler {
				return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
					if tc.actor != 0 {
						ctx := identity.WithUser(
							r.Context(),
							identity.UserIdentity{
								UserID: tc.actor,
							},
						)
						r = r.WithContext(ctx)
					}
					next.ServeHTTP(w, r)
				})
			}

			RegisterRoutes(router, handler, auth)

			req := httptest.NewRequest(
				http.MethodPost,
				"/user/closure?user_id=999",
				strings.NewReader(`{"user_id":999}`),
			)

			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Fatalf("status=%d expected=%d body=%s",
					rec.Code, tc.status, rec.Body.String())
			}

			if repo.calls != tc.calls {
				t.Fatalf("calls=%d expected=%d", repo.calls, tc.calls)
			}

			if tc.calls > 0 && repo.userID != tc.actor {
				t.Fatalf("foreign account accessed: %d", repo.userID)
			}

			if strings.Contains(rec.Body.String(), "private database error") {
				t.Fatal("internal database error disclosed")
			}

			if tc.status == 202 &&
				!strings.Contains(rec.Body.String(), string(tc.state)) {
				t.Fatal("closure state missing from response")
			}
		})
	}
}
