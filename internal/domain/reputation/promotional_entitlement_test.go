package reputation

import (
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
)

func TestCommercialPromotionalLeaderboard(t *testing.T) {
	promotional := func(
		family string,
		role string,
	) subscriptions.Entitlements {
		return subscriptions.Entitlements{
			PlanType:           family,
			RoleType:           role,
			SubscriptionTier:   "standard",
			Status:             "promotional",
			IsPromotional:      true,
			LeaderboardEnabled: true,
		}
	}

	families := []struct {
		family string
		role   string
	}{
		{"solo", "cleaner"},
		{"duo", "cleaner"},
		{"small_team", "cleaner"},
		{"company", "company"},
	}

	for _, tc := range families {
		t.Run(tc.family, func(t *testing.T) {
			access := promotional(tc.family, tc.role)

			if !leaderboardAccessAllowed(&access) {
				t.Fatal("eligible promotional leaderboard denied")
			}
		})
	}

	t.Run("non_cleaner_families_rejected", func(t *testing.T) {
		families := []struct {
			family string
			role   string
		}{
			{"household", "client"},
			{"business_client", "client"},
			{"recruiter", "recruiter"},
			{"unknown", "admin"},
		}

		for _, tc := range families {
			access := promotional(tc.family, tc.role)

			if leaderboardAccessAllowed(&access) {
				t.Fatalf("invalid family granted access: %s", tc.family)
			}
		}
	})

	t.Run("cross_role_rejected", func(t *testing.T) {
		access := promotional("solo", "client")

		if leaderboardAccessAllowed(&access) {
			t.Fatal("cross-role access granted")
		}

		access = promotional("company", "cleaner")

		if leaderboardAccessAllowed(&access) {
			t.Fatal("invalid company role granted access")
		}
	})

	t.Run("premium_promotion_rejected", func(t *testing.T) {
		access := promotional("solo", "cleaner")
		access.SubscriptionTier = "premium"

		if leaderboardAccessAllowed(&access) {
			t.Fatal("unapproved Premium promotion accepted")
		}
	})

	t.Run("inconsistent_promotional_identity_rejected", func(t *testing.T) {
		access := promotional("solo", "cleaner")
		access.IsActive = true

		if leaderboardAccessAllowed(&access) {
			t.Fatal("promotion masqueraded as paid access")
		}

		access = promotional("solo", "cleaner")
		access.IsTrial = true

		if leaderboardAccessAllowed(&access) {
			t.Fatal("promotion masqueraded as trial access")
		}

		access = promotional("solo", "cleaner")
		access.IsPromotional = false

		if leaderboardAccessAllowed(&access) {
			t.Fatal("unverified promotional status accepted")
		}

		access = promotional("solo", "cleaner")
		access.Status = "expired"

		if leaderboardAccessAllowed(&access) {
			t.Fatal("expired promotional status accepted")
		}
	})

	t.Run("disabled_feature_and_free_access_rejected", func(t *testing.T) {
		access := promotional("solo", "cleaner")
		access.LeaderboardEnabled = false

		if leaderboardAccessAllowed(&access) {
			t.Fatal("disabled leaderboard feature granted")
		}

		free := subscriptions.Entitlements{
			PlanType:           "solo",
			RoleType:           "cleaner",
			Status:             "expired",
			LeaderboardEnabled: false,
		}

		if leaderboardAccessAllowed(&free) {
			t.Fatal("free account received full leaderboard access")
		}

		if leaderboardAccessAllowed(nil) {
			t.Fatal("missing entitlement granted access")
		}
	})

	t.Run("existing_paid_access_preserved", func(t *testing.T) {
		for _, tier := range []string{"standard", "premium"} {
			access := subscriptions.Entitlements{
				PlanType:           "solo",
				RoleType:           "cleaner",
				SubscriptionTier:   tier,
				Status:             "active",
				IsActive:           true,
				LeaderboardEnabled: true,
			}

			if !leaderboardAccessAllowed(&access) {
				t.Fatalf("paid %s access rejected", tier)
			}
		}
	})
}
