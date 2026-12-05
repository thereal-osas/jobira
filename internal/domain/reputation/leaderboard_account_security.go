package reputation

import "errors"

var errUnsupportedCleaningLeaderboardType = errors.New(
	"unsupported cleaning leaderboard account type",
)

func supportedCleaningLeaderboardType(accountType string) bool {
	switch accountType {
	case "company", "duo", "small_team":
		return true
	default:
		return false
	}
}
