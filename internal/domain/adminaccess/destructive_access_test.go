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
		{"verification_queue", "GET", "/admin/verifications", true},
		{"verification_pending", "GET", "/admin/verifications/pending", true},
		{"verification_document", "GET", "/admin/verifications/7/document", true},
		{"verification_review", "PATCH", "/admin/verifications/7", true},
		{"verification_delete", "DELETE", "/admin/verifications/7", false},
		{"verification_bad_id", "PATCH", "/admin/verifications/all", false},
		{"verification_zero_id", "GET", "/admin/verifications/0/document", false},
		{"verification_lookalike", "GET", "/admin/verifications-export", false},
		{"verification_post", "POST", "/admin/verifications/7/document", false},
		{"profile_badge", "PATCH", "/profiles/7/verification", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if allowedOperationsRequest(tc.method, tc.path) != tc.allowed {
				t.Fatal("unexpected operational access decision")
			}
		})
	}
}
