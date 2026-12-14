package auth

import "testing"

func TestProtectedClosureAuthenticationPolicy(t *testing.T) {
	cases := []struct {
		status  string
		allowed bool
	}{
		{"active", true},
		{"suspended", false},
		{"closing", true},
		{"closed", false},
		{"", false},
		{"unknown", false},
	}

	for _, tc := range cases {
		name := tc.status
		if name == "" {
			name = "empty"
		}

		t.Run(name, func(t *testing.T) {
			if got := accountCanAuthenticate(tc.status); got != tc.allowed {
				t.Fatalf(
					"status=%q allowed=%v expected=%v",
					tc.status, got, tc.allowed,
				)
			}
		})
	}
}
