package adminaccess

import "testing"

func TestRestrictedAdminPermissionAcceptance(t *testing.T) {
	cases := []struct {
		name       string
		permission Permission
		expected   bool
	}{
		{"users_read", UsersRead, true},
		{"users_moderate", UsersModerate, true},
		{"jobs_read", JobsRead, true},
		{"jobs_moderate", JobsModerate, true},
		{"applications_read", ApplicationsRead, true},
		{"applications_moderate", ApplicationsModerate, true},
		{"bookings_read", BookingsRead, true},
		{"reports_read", ReportsRead, true},
		{"reports_moderate", ReportsModerate, true},
		{"media_moderate", MediaModerate, true},
		{"subscription_status", SubscriptionStatusRead, true},
		{"operations_analytics", OperationalAnalyticsRead, true},
		{"verifications_review", VerificationsReview, true},
		{"revenue_denied", "analytics.revenue.read", false},
		{"financial_denied", "analytics.financial.read", false},
		{"stripe_denied", "stripe.read", false},
		{"refund_denied", "billing.refund", false},
		{"pricing_denied", "subscriptions.prices.write", false},
		{"admin_creation_denied", "admins.create", false},
		{"admin_permissions_denied", "admins.permissions.write", false},
		{"security_denied", "security.write", false},
		{"identity_documents_denied", "documents.identity.read", false},
		{"wildcard_denied", "*", false},
		{"unknown_denied", "unknown", false},
		{"empty_denied", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if IsAssignable(tc.permission) != tc.expected {
				t.Fatal("unexpected permission classification")
			}

			access := Access{
				Restricted: true,
				Enabled:    true,
				Permissions: map[Permission]bool{
					tc.permission: true,
				},
			}

			if access.Allows(tc.permission) != tc.expected {
				t.Fatal("unexpected permission decision")
			}
		})
	}
}

func TestRestrictedAdminRevocationAcceptance(t *testing.T) {
	cases := []struct {
		name     string
		access   Access
		expected bool
	}{
		{
			"enabled_assigned",
			Access{true, true, map[Permission]bool{UsersRead: true}},
			true,
		},
		{
			"disabled_assigned",
			Access{true, false, map[Permission]bool{UsersRead: true}},
			false,
		},
		{
			"enabled_unassigned",
			Access{true, true, map[Permission]bool{}},
			false,
		},
		{
			"enabled_revoked",
			Access{true, true, map[Permission]bool{UsersRead: false}},
			false,
		},
		{
			"missing_permissions",
			Access{true, true, nil},
			false,
		},
		{
			"zero_value_denied",
			Access{},
			false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.access.Allows(UsersRead) != tc.expected {
				t.Fatal("unexpected access decision")
			}
		})
	}
}
