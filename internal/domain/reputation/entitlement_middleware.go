package reputation

import (
	"context"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type LeaderboardEntitlementReader interface {
	GetEntitlements(context.Context, uint) (*subscriptions.Entitlements, error)
}

func leaderboardAccessAllowed(e *subscriptions.Entitlements) bool {
	if e != nil && (e.IsPromotional || e.Status == "promotional") {
		if !e.IsPromotional ||
			e.Status != "promotional" ||
			e.IsActive ||
			e.IsTrial ||
			e.SubscriptionTier != "standard" ||
			!e.LeaderboardEnabled {
			return false
		}

		switch e.PlanType {
		case "solo", "duo", "small_team":
			return e.RoleType == "cleaner"
		case "company":
			return e.RoleType == "company"
		default:
			return false
		}
	}

	if e == nil || (!e.IsActive && !e.IsTrial) {
		return false
	}

	if e.LeaderboardEnabled {
		return true
	}

	if e.SubscriptionTier != "legacy" {
		return false
	}

	switch e.PlanType {
	case subscriptions.PlanTypeSolo,
		subscriptions.PlanTypeDuo,
		subscriptions.PlanTypeSmallTeam,
		subscriptions.PlanTypeCompany:
		return true
	default:
		return false
	}
}

func RequireLeaderboard(reader LeaderboardEntitlementReader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			user, err := identity.FromContext(r.Context())
			if err != nil || user.UserID == 0 {
				http.Error(w, "authentication required", http.StatusUnauthorized)
				return
			}

			if reader == nil {
				http.Error(w, "entitlement unavailable", http.StatusServiceUnavailable)
				return
			}

			entitlement, err := reader.GetEntitlements(r.Context(), user.UserID)
			if err != nil || !leaderboardAccessAllowed(entitlement) {
				http.Error(w, "leaderboard subscription required", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
