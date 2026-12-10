package commercialpolicy

import (
	"testing"
	"time"
)

func TestCommercialPromotionalStandard(t *testing.T) {
	cases := []struct {
		name         string
		role         string
		family       string
		applications bool
		posting      bool
		leaderboard  bool
		radar        bool
		pulse        bool
		analytics    bool
		properties   int
		members      int
	}{
		{
			name:         "solo_standard",
			role:         "cleaner",
			family:       "solo",
			applications: true,
			leaderboard:  true,
			radar:        true,
			pulse:        true,
			analytics:    true,
		},
		{
			name:         "duo_standard",
			role:         "cleaner",
			family:       "duo",
			applications: true,
			leaderboard:  true,
		},
		{
			name:         "small_team_standard",
			role:         "cleaner",
			family:       "small_team",
			applications: true,
			leaderboard:  true,
		},
		{
			name:         "company_standard",
			role:         "company",
			family:       "company",
			applications: true,
			posting:      true,
			leaderboard:  true,
			members:      4,
		},
		{
			name:    "recruiter_standard",
			role:    "recruiter",
			family:  "recruiter",
			posting: true,
		},
		{
			name:       "household_standard",
			role:       "client",
			family:     "household",
			posting:    true,
			properties: 1,
		},
		{
			name:       "business_client_standard",
			role:       "client",
			family:     "business_client",
			posting:    true,
			properties: 5,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			access := ResolvePromotionalStandardAccess(
				tc.role,
				tc.family,
				"active",
				PromotionFreeStandard,
				true,
				false,
			)

			if !access.Granted ||
				access.Tier != "standard" ||
				access.Family != tc.family ||
				access.UnlimitedApplications != tc.applications ||
				access.UnlimitedJobPosting != tc.posting ||
				access.LeaderboardEnabled != tc.leaderboard ||
				access.JobRadarEnabled != tc.radar ||
				access.JobPulseEnabled != tc.pulse ||
				access.AnalyticsEnabled != tc.analytics ||
				access.PropertyLimit != tc.properties ||
				access.IncludedWorkspaceMembers != tc.members {
				t.Fatalf("unexpected access: %+v", access)
			}
		})
	}

	t.Run("launch_phase_boundaries", func(t *testing.T) {
		start := time.Date(
			2027, time.March, 1,
			0, 0, 0, 0, time.UTC,
		)

		cases := []struct {
			name     string
			enabled  bool
			start    time.Time
			now      time.Time
			phase    PromotionalPhase
			discount int
		}{
			{
				"disabled", false, start, start,
				PromotionInactive, 0,
			},
			{
				"missing_start", true, time.Time{}, start,
				PromotionInactive, 0,
			},
			{
				"before_launch", true, start,
				start.Add(-time.Nanosecond),
				PromotionInactive, 0,
			},
			{
				"exact_launch", true, start, start,
				PromotionFreeStandard, 0,
			},
			{
				"end_of_free_period", true, start,
				start.AddDate(0, 2, 0).Add(-time.Nanosecond),
				PromotionFreeStandard, 0,
			},
			{
				"exact_discount_start", true, start,
				start.AddDate(0, 2, 0),
				PromotionDiscounted, 20,
			},
			{
				"end_of_discount", true, start,
				start.AddDate(0, 4, 0).Add(-time.Nanosecond),
				PromotionDiscounted, 20,
			},
			{
				"exact_normal_pricing", true, start,
				start.AddDate(0, 4, 0),
				PromotionNormalPricing, 0,
			},
			{
				"long_after_launch", true, start,
				start.AddDate(1, 0, 0),
				PromotionNormalPricing, 0,
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				phase := ResolvePromotionalPhase(
					tc.enabled, tc.start, tc.now,
				)

				if phase != tc.phase {
					t.Fatalf(
						"expected %s, got %s",
						tc.phase, phase,
					)
				}

				if LaunchDiscountPercentage(phase) != tc.discount {
					t.Fatal("incorrect promotional discount")
				}
			})
		}
	})

	t.Run("account_eligibility_and_family_isolation", func(t *testing.T) {
		cases := []struct {
			name      string
			role      string
			family    string
			status    string
			available bool
		}{
			{"inactive", "cleaner", "solo", "inactive", true},
			{"suspended", "cleaner", "solo", "suspended", true},
			{"wrong_cleaner_role", "client", "solo", "active", true},
			{"wrong_client_role", "cleaner", "household", "active", true},
			{"wrong_company_role", "cleaner", "company", "active", true},
			{"admin", "admin", "", "active", true},
			{"unknown_family", "client", "unknown", "active", true},
			{"disabled_standard", "cleaner", "solo", "active", false},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				access := ResolvePromotionalStandardAccess(
					tc.role,
					tc.family,
					tc.status,
					PromotionFreeStandard,
					tc.available,
					false,
				)

				if access != (PromotionalStandardAccess{}) {
					t.Fatalf("ineligible access granted: %+v", access)
				}
			})
		}
	})

	t.Run("paid_precedence_and_expiry", func(t *testing.T) {
		paid := ResolvePromotionalStandardAccess(
			"client",
			"business_client",
			"active",
			PromotionFreeStandard,
			true,
			true,
		)

		if paid.Granted {
			t.Fatal("promotion attempted to replace paid access")
		}

		phases := []PromotionalPhase{
			PromotionInactive,
			PromotionDiscounted,
			PromotionNormalPricing,
		}

		for _, phase := range phases {
			access := ResolvePromotionalStandardAccess(
				"company",
				"company",
				"active",
				phase,
				true,
				false,
			)

			if access != (PromotionalStandardAccess{}) {
				t.Fatalf("free Standard access outside launch: %+v", access)
			}
		}
	})
}
