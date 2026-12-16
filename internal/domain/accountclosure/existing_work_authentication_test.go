package accountclosure

import "testing"

func TestExistingWorkAuthenticationAcceptance(t *testing.T) {
	cases := []struct {
		name    string
		status  string
		allowed bool
	}{
		{"01_active", "active", true},
		{"02_closing", "closing", true},
		{"03_closed", "closed", false},
		{"04_suspended", "suspended", false},
		{"05_unknown", "unknown", false},
		{"06_empty", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual := allowsExistingWorkAuthentication(tc.status)

			if actual != tc.allowed {
				t.Fatalf("expected %v, got %v", tc.allowed, actual)
			}
		})
	}
}
