package adminaccess

import "testing"

func TestFinalOperationsAcceptance(t *testing.T) {
	cases := []struct {
		name    string
		method  string
		path    string
		allowed bool
	}{
		{"media_queue", "GET",
			"/admin/operations/media", true},
		{"media_approve", "POST",
			"/admin/operations/media/1/approve", true},
		{"media_reject", "POST",
			"/admin/operations/media/1/reject", true},
		{"report_resolve", "POST",
			"/admin/operations/reports/1/resolve", true},
		{"report_dismiss", "POST",
			"/admin/operations/reports/1/dismiss", true},
		{"cleaner_report_queue", "GET",
			"/admin/operations/cleaner-reports", true},
		{"cleaner_report_resolve", "POST",
			"/admin/operations/cleaner-reports/1/resolve", true},
		{"cleaner_report_dismiss", "POST",
			"/admin/operations/cleaner-reports/1/dismiss", true},
		{"report_reopen_denied", "POST",
			"/admin/operations/reports/1/reopen", false},
		{"media_delete_denied", "DELETE",
			"/admin/operations/media/1", false},
		{"financial_access_denied", "GET",
			"/admin/command-centre", false},
		{"invalid_target_denied", "POST",
			"/admin/operations/media/0/approve", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := allowedOperationsRequest(
				tc.method, tc.path,
			)

			if actual != tc.allowed {
				t.Fatalf(
					"expected %v, received %v",
					tc.allowed, actual,
				)
			}
		})
	}
}
