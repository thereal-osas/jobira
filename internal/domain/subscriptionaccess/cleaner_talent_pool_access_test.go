package subscriptionaccess

import "testing"

func TestCleanerTalentPoolSubscriptionEntitlements(t *testing.T) {
	cases := []struct {
		tier         string
		expectedTier string
		eligible     bool
	}{
		{"free", "free", false},
		{"standard", "standard", true},
		{"premium", "premium", true},
		{"expired", "free", false},
		{"cancelled", "free", false},
		{"past_due", "free", false},
		{"inactive", "free", false},
		{"enterprise", "free", false},
		{"", "free", false},
	}

	for _, tc := range cases {
		t.Run(tc.tier, func(t *testing.T) {
			access := ResolveCleanerTalentPoolAccess(tc.tier)

			if access.Tier != tc.expectedTier ||
				access.Eligible != tc.eligible {
				t.Fatalf("unexpected cleaner entitlement: %+v", access)
			}
		})
	}
}
