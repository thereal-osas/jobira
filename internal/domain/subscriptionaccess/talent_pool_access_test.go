package subscriptionaccess

import "testing"

func TestTalentPoolCommercialEntitlements(t *testing.T) {
	cases := []struct {
		name         string
		tier         string
		expectedTier string
		capacity     int
		bulk         bool
	}{
		{"free", "free", "free", 0, false},
		{"standard", "standard", "standard", 15, false},
		{"premium", "premium", "premium", 50, true},
		{"empty", "", "free", 0, false},
		{"unknown", "unknown", "free", 0, false},
		{"expired", "expired", "free", 0, false},
		{"cancelled", "cancelled", "free", 0, false},
		{"past_due", "past_due", "free", 0, false},
		{"inactive", "inactive", "free", 0, false},
		{"invalid_tier", "enterprise", "free", 0, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			access := ResolveTalentPoolAccess(tc.tier)

			if access.Tier != tc.expectedTier ||
				access.Capacity != tc.capacity ||
				access.BulkInvitations != tc.bulk {
				t.Fatalf("Unexpected entitlement: %+v", access)
			}
		})
	}
}
