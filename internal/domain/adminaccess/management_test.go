package adminaccess

import "testing"

func TestManagementPermissionAcceptance(t *testing.T) {
	cases := []struct {
		name        string
		permissions []Permission
		allowed     bool
	}{
		{"empty", nil, true},
		{"users", []Permission{UsersRead}, true},
		{"jobs", []Permission{JobsRead, JobsModerate}, true},
		{"applications", []Permission{ApplicationsRead}, true},
		{"operations", []Permission{OperationalAnalyticsRead}, true},
		{"duplicate", []Permission{UsersRead, UsersRead}, false},
		{"revenue", []Permission{"analytics.revenue.read"}, false},
		{"refund", []Permission{"billing.refund"}, false},
		{"admin_create", []Permission{"admins.create"}, false},
		{"security", []Permission{"security.write"}, false},
		{"wildcard", []Permission{"*"}, false},
		{"unknown", []Permission{"unknown"}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			allowed := validatePermissions(tc.permissions) == nil

			if allowed != tc.allowed {
				t.Fatal("unexpected management permission decision")
			}
		})
	}
}
