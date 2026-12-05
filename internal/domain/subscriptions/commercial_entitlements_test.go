package subscriptions

import "testing"

func TestCommercialEntitlements(t *testing.T) {
	cases := []struct {
		name           string
		family         string
		role           string
		tier           string
		access         bool
		apply          bool
		post           bool
		unlimitedApply bool
		unlimitedPost  bool
		leaderboard    bool
		radar          bool
	}{
		{
			"solo_standard", "solo", "cleaner",
			"standard", true, true, false,
			true, false, true, true,
		},
		{
			"solo_premium", "solo", "cleaner",
			"premium", true, true, false,
			true, false, true, true,
		},
		{
			"duo_standard", "duo", "cleaner",
			"standard", true, true, false,
			true, false, true, false,
		},
		{
			"small_team_premium", "small_team", "cleaner",
			"premium", true, true, false,
			true, false, true, false,
		},
		{
			"company_standard", "company", "company",
			"standard", true, true, true,
			true, true, true, false,
		},
		{
			"recruiter_premium", "recruiter", "recruiter",
			"premium", true, false, true,
			false, true, false, false,
		},
		{
			"household_standard", "household", "client",
			"standard", true, false, true,
			false, true, false, false,
		},
		{
			"business_premium", "business_client", "client",
			"premium", true, false, true,
			false, true, false, false,
		},
		{
			"expired_subscription", "solo", "cleaner",
			"premium", false, true, true,
			false, false, false, false,
		},
		{
			"legacy_subscription", "solo", "cleaner",
			"legacy", true, true, false,
			false, false, false, false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			plan := &SubscriptionPlan{
				PlanType:         tc.family,
				RoleType:         tc.role,
				SubscriptionTier: tc.tier,
			}

			entitlements := &Entitlements{
				CanApply:   tc.apply,
				CanPostJob: tc.post,
			}

			applyCommercialEntitlements(
				entitlements,
				plan,
				tc.access,
			)

			if entitlements.UnlimitedApplications != tc.unlimitedApply {
				t.Fatal("unexpected unlimited application entitlement")
			}

			if entitlements.UnlimitedJobPosting != tc.unlimitedPost {
				t.Fatal("unexpected unlimited posting entitlement")
			}

			if entitlements.LeaderboardEnabled != tc.leaderboard {
				t.Fatal("unexpected leaderboard entitlement")
			}

			if entitlements.JobRadarEnabled != tc.radar {
				t.Fatal("unexpected Job Radar entitlement")
			}
		})
	}
}
