package auth

import "testing"

func TestClosureLoginAcceptance(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		allowed bool
	}{
		{"01_active", "active", true},
		{"02_closing", "closing", true},
		{"03_closed", "closed", false},
		{"04_suspended", "suspended", false},
		{"05_empty", "", false},
		{"06_unknown", "unknown", false},
		{"07_deleted", "deleted", false},
		{"08_pending", "pending", false},
		{"09_uppercase_active", "ACTIVE", false},
		{"10_uppercase_closing", "CLOSING", false},
		{"11_whitespace_active", " active", false},
		{"12_whitespace_closing", "closing ", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := accountCanAuthenticate(tc.status)

			if actual != tc.allowed {
				t.Fatalf(
					"status %q: expected %v, got %v",
					tc.status, tc.allowed, actual,
				)
			}
		})
	}
}
