package reputation

import (
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
)

func TestCommercialLeaderboardAccess(t *testing.T) {
	cases := []struct {
		name string
		e    *subscriptions.Entitlements
		want bool
	}{
		{"missing", nil, false},
		{"free", &subscriptions.Entitlements{}, false},
		{"standard", &subscriptions.Entitlements{SubscriptionTier: "standard", IsActive: true, LeaderboardEnabled: true}, true},
		{"premium", &subscriptions.Entitlements{SubscriptionTier: "premium", IsActive: true, LeaderboardEnabled: true}, true},
		{"expired", &subscriptions.Entitlements{SubscriptionTier: "standard", LeaderboardEnabled: true}, false},
		{"trial", &subscriptions.Entitlements{SubscriptionTier: "standard", IsTrial: true, LeaderboardEnabled: true}, true},
		{"without_entitlement", &subscriptions.Entitlements{SubscriptionTier: "standard", IsActive: true}, false},
		{"legacy_solo", &subscriptions.Entitlements{SubscriptionTier: "legacy", PlanType: subscriptions.PlanTypeSolo, IsActive: true}, true},
		{"legacy_company", &subscriptions.Entitlements{SubscriptionTier: "legacy", PlanType: subscriptions.PlanTypeCompany, IsActive: true}, true},
		{"legacy_household", &subscriptions.Entitlements{SubscriptionTier: "legacy", PlanType: subscriptions.PlanTyepHousehold, IsActive: true}, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := leaderboardAccessAllowed(tc.e); got != tc.want {
				t.Fatalf("want %v, got %v", tc.want, got)
			}
		})
	}
}
