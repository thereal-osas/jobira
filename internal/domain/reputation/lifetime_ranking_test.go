package reputation

import "testing"

func TestLifetimeLeaderboardRanking(t *testing.T) {
	for _, tc := range []struct {
		name     string
		left     int64
		right    int64
		expected int
	}{
		{"higher_xp", 500, 100, 1},
		{"lower_xp", 100, 500, -1},
		{"equal_xp", 500, 500, 0},
		{"uncapped_xp", 1000000, 999999, 1},
		{"large_int64", 5000000000, 4000000000, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := compareLeaderboardEntries(
				LeaderboardEntry{LifetimeXP: tc.left},
				LeaderboardEntry{LifetimeXP: tc.right},
				"lifetime_xp",
			)
			if got != tc.expected {
				t.Fatalf("comparison=%d expected=%d", got, tc.expected)
			}
		})
	}
}

func TestLifetimeLeaderboardOrdering(t *testing.T) {
	entries := []LeaderboardEntry{
		{CleanerID: 1, LifetimeXP: 100, ReputationScore: 100},
		{CleanerID: 2, LifetimeXP: 500, ReputationScore: 70},
		{CleanerID: 3, LifetimeXP: 1000, ReputationScore: 80},
	}

	sortLeaderboardEntries(entries, "lifetime_xp", "desc")

	if entries[0].CleanerID != 3 ||
		entries[1].CleanerID != 2 ||
		entries[2].CleanerID != 1 {
		t.Fatal("incorrect lifetime XP ordering")
	}

	sortLeaderboardEntries(entries, "reputation", "desc")

	if entries[0].CleanerID != 1 {
		t.Fatal("existing reputation ordering changed")
	}
}

func TestLifetimeLeaderboardReleaseGuard(t *testing.T) {
	filters := LeaderboardFilters{SortBy: "lifetime_xp"}
	normaliseLeaderboardFilters(&filters)

	if !lifetimeLeaderboardReleased &&
		filters.SortBy != "reputation" {
		t.Fatal("unreleased XP ranking became accessible")
	}
}
