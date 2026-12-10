package billing

import "testing"

func TestBusinessClientFamilySecurity(t *testing.T) {
	cases := []struct {
		role    string
		family  string
		allowed bool
	}{
		{"client", "business_client", true},
		{"client", "household", true},
		{"cleaner", "business_client", false},
		{"company", "business_client", false},
		{"recruiter", "business_client", false},
		{"admin", "business_client", false},
		{"", "business_client", false},
		{"client", "unknown", false},
	}

	for _, tc := range cases {
		t.Run(tc.role+"/"+tc.family, func(t *testing.T) {
			if got := validSubscriptionFamily(tc.role, tc.family); got != tc.allowed {
				t.Fatalf("got %v, want %v", got, tc.allowed)
			}
		})
	}

	transitions := []struct {
		from    string
		to      string
		allowed bool
	}{
		{"business_client", "business_client", true},
		{"household", "household", true},
		{"household", "business_client", false},
		{"business_client", "household", false},
		{"business_client", "recruiter", false},
		{"business_client", "company", false},
		{"business_client", "solo", false},
	}

	for _, tc := range transitions {
		t.Run(tc.from+"_to_"+tc.to, func(t *testing.T) {
			err := validateSubscriptionFamilyChange(
				"client", tc.from, "client", tc.to,
			)

			if (err == nil) != tc.allowed {
				t.Fatalf("unexpected transition result: %v", err)
			}
		})
	}
}
