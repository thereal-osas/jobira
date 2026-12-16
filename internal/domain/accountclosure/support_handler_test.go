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

type closureSupportTestRepository struct {
	calls   int
	userID  uint
	adminID uint
	reason  string
	err     error
}

func (r *closureSupportTestRepository) CompleteProtectedClosureByAdmin(
	ctx context.Context,
	userID uint,
	adminID uint,
	reason string,
) (State, error) {
	r.calls++
	r.userID = userID
	r.adminID = adminID
	r.reason = reason

	if r.err != nil {
		return "", r.err
	}

	return State("closed"), nil
}

func TestClosureSupportHTTPAcceptance(t *testing.T) {
	cases := []struct {
		name    string
		role    string
		actor   uint
		target  string
		body    string
		repoErr error
		want    int
		calls   int
	}{
		{
			"01_unauthenticated", "", 0, "42",
			`{"reason":"resolved"}`, nil, 401, 0,
		},
		{
			"02_non_admin", "client", 7, "42",
			`{"reason":"resolved"}`, nil, 403, 0,
		},
		{
			"03_self_completion", "admin", 42, "42",
			`{"reason":"resolved"}`, nil, 403, 0,
		},
		{
			"04_invalid_target", "admin", 7, "invalid",
			`{"reason":"resolved"}`, nil, 400, 0,
		},
		{
			"05_zero_target", "admin", 7, "0",
			`{"reason":"resolved"}`, nil, 400, 0,
		},
		{
			"06_missing_reason", "admin", 7, "42",
			`{}`, nil, 400, 0,
		},
		{
			"07_unknown_field", "admin", 7, "42",
			`{"reason":"resolved","override":true}`,
			nil, 400, 0,
		},
		{
			"08_trailing_json", "admin", 7, "42",
			`{"reason":"resolved"} {}`, nil, 400, 0,
		},
		{
			"09_database_authorization_denied",
			"admin", 7, "42",
			`{"reason":"resolved"}`,
			ErrClosureSupportForbidden, 403, 1,
		},
		{
			"10_outstanding_obligations",
			"admin", 7, "42",
			`{"reason":"resolved"}`,
			ErrOutstandingObligations, 409, 1,
		},
		{
			"11_repository_failure",
			"admin", 7, "42",
			`{"reason":"resolved"}`,
			errors.New("database unavailable"), 500, 1,
		},
		{
			"12_authorized_completion",
			"admin", 7, "42",
			`{"reason":" resolved "}`, nil, 200, 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &closureSupportTestRepository{
				err: tc.repoErr,
			}

			handler := NewSupportHandler(repo)
			router := chi.NewRouter()

			router.Post(
				"/admin/users/{userID}/closure/complete",
				handler.CompleteClosure,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/admin/users/"+tc.target+"/closure/complete",
				strings.NewReader(tc.body),
			)

			if tc.actor != 0 {
				req = req.WithContext(
					identity.WithUser(
						req.Context(),
						identity.UserIdentity{
							UserID: tc.actor,
							Role:   tc.role,
						},
					),
				)
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			if recorder.Code != tc.want {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tc.want,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if repo.calls != tc.calls {
				t.Fatalf(
					"expected %d calls, got %d",
					tc.calls,
					repo.calls,
				)
			}

			if tc.want == 200 {
				if repo.userID != 42 ||
					repo.adminID != 7 ||
					repo.reason != "resolved" {
					t.Fatal("incorrect completion identity or reason")
				}

				if !strings.Contains(
					recorder.Body.String(),
					`"account_status":"closed"`,
				) {
					t.Fatal("missing closed account response")
				}
			}
		})
	}
}
