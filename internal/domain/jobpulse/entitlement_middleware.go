package jobpulse

import (
	"context"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

type EntitlementReader interface {
	GetEntitlements(context.Context, uint) (*subscriptions.Entitlements, error)
}

func RequireJobPulse(reader EntitlementReader) func(http.Handler) http.Handler {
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
			if err != nil || entitlement == nil {
				http.Error(w, "job pulse access unavailable", http.StatusForbidden)
				return
			}

			if !entitlement.JobPulseEnabled ||
				(!entitlement.IsActive && !entitlement.IsTrial) {
				http.Error(w, "job pulse entitlement required", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
