package reputation

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestCommercialReferralLeaderboardPoints(t *testing.T) {
	cases := []struct {
		name     string
		value    interface{}
		expected string
	}{
		{"solo_no_referrals", LeaderboardEntry{
			ReferralPoints: 0,
		}, `"referral_points":0`},

		{"solo_one_referral", LeaderboardEntry{
			ReferralPoints: 2,
		}, `"referral_points":2`},

		{"solo_multiple_referrals", LeaderboardEntry{
			ReferralPoints: 10,
		}, `"referral_points":10`},

		{"solo_uncapped", LeaderboardEntry{
			ReferralPoints: 200,
		}, `"referral_points":200`},

		{"team_no_referrals", CompanyLeaderboardEntry{
			ReferralPoints: 0,
		}, `"referral_points":0`},

		{"team_one_referral", CompanyLeaderboardEntry{
			ReferralPoints: 2,
		}, `"referral_points":2`},

		{"team_multiple_referrals", CompanyLeaderboardEntry{
			ReferralPoints: 20,
		}, `"referral_points":20`},

		{"team_uncapped", CompanyLeaderboardEntry{
			ReferralPoints: 400,
		}, `"referral_points":400`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := json.Marshal(tc.value)
			if err != nil {
				t.Fatal(err)
			}

			if !strings.Contains(string(raw), tc.expected) {
				t.Fatalf("unexpected response: %s", raw)
			}
		})
	}

	t.Run("solo_reputation_independent", func(t *testing.T) {
		entry := LeaderboardEntry{
			CleanerID:      1,
			ReferralPoints: 200,
		}

		enrichLeaderboardEntry(&entry)

		if entry.ReferralPoints != 200 {
			t.Fatal("referral points changed during reputation calculation")
		}

		if entry.ReputationScore > 100 {
			t.Fatal("professional reputation exceeded 100")
		}
	})

	t.Run("team_reputation_independent", func(t *testing.T) {
		entry := CompanyLeaderboardEntry{
			CompanyID:      1,
			ReferralPoints: 400,
			CompletedJobs:  25,
			TotalReviews:   25,
			AverageRating:  5,
			RepeatClients:  25,
		}

		scoreCompany(&entry)

		if entry.ReferralPoints != 400 {
			t.Fatal("team referral points changed")
		}

		if entry.ReputationScore != 100 {
			t.Fatalf("unexpected reputation: %d", entry.ReputationScore)
		}
	})
}
