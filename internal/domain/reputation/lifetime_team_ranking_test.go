package reputation

import "testing"

func TestLifetimeTeamRanking(t *testing.T) {
	for _, family := range []string{
		"company", "duo", "small_team",
	} {
		t.Run(family, func(t *testing.T) {
			a := CompanyLeaderboardEntry{
				CompanyID:       1,
				LifetimeXP:      5000000000,
				ReputationScore: 70,
			}

			b := CompanyLeaderboardEntry{
				CompanyID:       2,
				LifetimeXP:      100,
				ReputationScore: 100,
			}

			if !companyLeaderboardLess(a, b, true) {
				t.Fatal("higher lifetime XP must rank first")
			}

			if companyLeaderboardLess(a, b, false) {
				t.Fatal("existing reputation ranking changed")
			}

			b.LifetimeXP = a.LifetimeXP

			if companyLeaderboardLess(a, b, true) {
				t.Fatal("reputation tie breaker failed")
			}

			b.ReputationScore = a.ReputationScore

			if !companyLeaderboardLess(a, b, true) {
				t.Fatal("deterministic ID tie breaker failed")
			}
		})
	}
}
