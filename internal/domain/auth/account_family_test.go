package auth

import "testing"

func TestRegistrationAccountFamily(t *testing.T) {
	cases := []struct {
		requested string
		family    string
		role      string
		allowed   bool
	}{
		{"solo", "solo", "cleaner", true},
		{"duo", "duo", "cleaner", true},
		{"small_team", "small_team", "cleaner", true},
		{"company", "company", "company", true},
		{"recruiter", "recruiter", "recruiter", true},
		{"household", "household", "client", true},
		{"business_client", "business_client", "client", true},
		{"", "", "user", true},
		{" household ", "household", "client", true},
		{"admin", "", "", false},
		{"superadmin", "", "", false},
		{"premium", "", "", false},
		{"standard", "", "", false},
		{"unknown", "", "", false},
		{"user", "", "", false},
		{"HOUSEHOLD", "", "", false},
	}

	for _, tc := range cases {
		t.Run(tc.requested, func(t *testing.T) {
			family, role, err :=
				resolveRegistrationFamily(tc.requested)

			if (err == nil) != tc.allowed {
				t.Fatalf("unexpected error: %v", err)
			}

			if family != tc.family || role != tc.role {
				t.Fatalf(
					"unexpected family/role: %q/%q",
					family, role,
				)
			}
		})
	}
}
