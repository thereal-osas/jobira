package adminaccess

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRestrictedSessionIsolation(t *testing.T) {
	cases := []struct {
		name     string
		role     string
		path     string
		expected int
	}{
		{"operations_users", RestrictedRole, "/admin/operations/users", 204},
		{"operations_jobs", RestrictedRole, "/admin/operations/jobs", 204},
		{"operations_applications", RestrictedRole, "/admin/operations/applications", 204},
		{"own_account", RestrictedRole, "/user/me", 204},
		{"financial_dashboard", RestrictedRole, "/admin/command-centre", 403},
		{"financial_analytics", RestrictedRole, "/admin/analytics/revenue", 403},
		{"billing", RestrictedRole, "/billing/portal", 403},
		{"administrator_creation", RestrictedRole, "/admin/access/accounts", 403},
		{"ordinary_job_mutation", RestrictedRole, "/jobs/1", 403},
		{"ordinary_booking", RestrictedRole, "/bookings/1", 403},
		{"ordinary_chat", RestrictedRole, "/chat/conversations", 403},
		{"super_preserved", "admin", "/admin/command-centre", 204},
		{"ordinary_user_preserved", "cleaner", "/jobs", 204},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodGet, tc.path, nil,
			)

			req = req.WithContext(identity.WithUser(
				req.Context(),
				identity.UserIdentity{
					UserID: 10,
					Role:   tc.role,
				},
			))

			recorder := httptest.NewRecorder()

			handler := IsolateRestrictedSession(
				http.HandlerFunc(func(
					w http.ResponseWriter,
					r *http.Request,
				) {
					w.WriteHeader(204)
				}),
			)

			handler.ServeHTTP(recorder, req)

			if recorder.Code != tc.expected {
				t.Fatalf(
					"expected %d, got %d",
					tc.expected, recorder.Code,
				)
			}
		})
	}
}
