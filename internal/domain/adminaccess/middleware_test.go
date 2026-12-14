package adminaccess

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type acceptanceReader struct {
	access Access
	err    error
}

func (r *acceptanceReader) Load(
	_ context.Context,
	_ uint,
) (Access, error) {
	return r.access, r.err
}

func TestAdminAuthorizationAcceptance(t *testing.T) {
	super := Access{Enabled: true}

	restricted := Access{
		Restricted: true,
		Enabled:    true,
		Permissions: map[Permission]bool{
			UsersRead: true,
			JobsRead:  true,
		},
	}

	disabled := restricted
	disabled.Enabled = false

	cases := []struct {
		name       string
		role       string
		access     Access
		permission Permission
		superOnly  bool
		failure    error
		expected   int
	}{
		{"super_full", "admin", super, UsersRead, true, nil, 204},
		{"super_operations", "admin", super, JobsRead, false, nil, 204},
		{"restricted_users", RestrictedRole, restricted, UsersRead, false, nil, 204},
		{"restricted_jobs", RestrictedRole, restricted, JobsRead, false, nil, 204},
		{"unassigned_denied", RestrictedRole, restricted, ReportsRead, false, nil, 403},
		{"financial_denied", RestrictedRole, restricted, "analytics.revenue.read", false, nil, 403},
		{"super_denied", RestrictedRole, restricted, UsersRead, true, nil, 403},
		{"disabled_denied", RestrictedRole, disabled, UsersRead, false, nil, 403},
		{"stale_admin_denied", "admin", restricted, UsersRead, true, nil, 403},
		{"cleaner_denied", "cleaner", super, UsersRead, false, nil, 403},
		{"client_denied", "client", super, UsersRead, false, nil, 403},
		{"repository_failure", "admin", super, UsersRead, true, errors.New("failure"), 403},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &acceptanceReader{
				access: tc.access,
				err:    tc.failure,
			}

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(http.StatusNoContent)
			})

			guard := RequirePermission(reader, tc.permission)

			if tc.superOnly {
				guard = RequireSuperAdministrator(reader)
			}

			req := httptest.NewRequest(http.MethodGet, "/", nil)

			req = req.WithContext(identity.WithUser(
				req.Context(),
				identity.UserIdentity{
					UserID: 10,
					Role:   tc.role,
				},
			))

			recorder := httptest.NewRecorder()
			guard(next).ServeHTTP(recorder, req)

			if recorder.Code != tc.expected {
				t.Fatalf("expected %d, got %d", tc.expected, recorder.Code)
			}
		})
	}
}

func TestAdminIdentityResolutionAcceptance(t *testing.T) {
	cases := []struct {
		name           string
		role           string
		access         Access
		failure        error
		expectedRole   string
		expectedStatus int
	}{
		{"super_preserved", "admin", Access{Enabled: true}, nil, "admin", 204},
		{"restricted_downgraded", "admin", Access{Restricted: true, Enabled: true}, nil, RestrictedRole, 204},
		{"disabled_blocked", "admin", Access{Restricted: true}, nil, "", 403},
		{"database_failure", "admin", Access{}, errors.New("failure"), "", 403},
		{"cleaner_unchanged", "cleaner", Access{}, nil, "cleaner", 204},
		{"client_unchanged", "client", Access{}, nil, "client", 204},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader := &acceptanceReader{
				access: tc.access,
				err:    tc.failure,
			}

			next := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				actor, err := identity.FromContext(r.Context())

				if err != nil || actor.Role != tc.expectedRole {
					t.Fatal("unexpected resolved identity")
				}

				w.WriteHeader(http.StatusNoContent)
			})

			req := httptest.NewRequest(http.MethodGet, "/", nil)

			req = req.WithContext(identity.WithUser(
				req.Context(),
				identity.UserIdentity{
					UserID: 10,
					Role:   tc.role,
				},
			))

			recorder := httptest.NewRecorder()
			ResolveIdentity(reader)(next).ServeHTTP(recorder, req)

			if recorder.Code != tc.expectedStatus {
				t.Fatalf("expected %d, got %d", tc.expectedStatus, recorder.Code)
			}
		})
	}
}
