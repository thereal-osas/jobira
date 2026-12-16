package adminaccess

import "testing"

func TestPlanSoftDisableCompatibility(t *testing.T) {
	cases := []struct {
		path    string
		allowed bool
	}{
		{"/admin/subscriptions/plans/1", true},
		{"/admin/subscriptions/plans/25", true},
		{"/admin/subscriptions/plans/0", false},
		{"/admin/subscriptions/plans/-1", false},
		{"/admin/subscriptions/plans/all", false},
		{"/admin/subscriptions/plans/1/delete", false},
		{"/admin/subscriptions/plans/", false},
		{"/admin/users/1", false},
		{"/jobs/1", false},
		{"/admin/operations/media/1", false},
		{"/admin/operations/reports/1", false},
		{"/admin/access/accounts/1", false},
	}

	for _, tc := range cases {
		t.Run(tc.path, func(t *testing.T) {
			if allowedPlanSoftDisable(tc.path) != tc.allowed {
				t.Fatal("incorrect deletion exception")
			}

			if allowedOperationsRequest("DELETE", tc.path) {
				t.Fatal("restricted administrator deletion permitted")
			}
		})
	}
}
