package adminaccess

import "testing"

func TestDestructiveAccessAcceptance(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		path    string
		allowed bool
	}{
		{"delete_user", "DELETE", "/admin/operations/users/1", false},
		{"delete_job", "DELETE", "/admin/operations/jobs/1", false},
		{"delete_application", "DELETE", "/admin/operations/applications/1", false},
		{"delete_booking", "DELETE", "/admin/operations/bookings/1", false},
		{"delete_database", "POST", "/admin/operations/database/delete", false},
		{"delete_platform", "POST", "/admin/operations/platform/delete", false},
		{"delete_audit", "DELETE", "/admin/operations/audit/1", false},
		{"bulk_delete", "POST", "/admin/operations/users/bulk-delete", false},
		{"unknown_route", "GET", "/admin/operations/future", false},
		{"suspend", "POST", "/admin/operations/users/1/suspend", true},
		{"reactivate", "POST", "/admin/operations/users/1/reactivate", true},
		{"pause", "POST", "/admin/operations/jobs/1/pause", true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if allowedOperationsRequest(tc.method, tc.path) != tc.allowed {
				t.Fatal("unexpected operational access decision")
			}
		})
	}
}
