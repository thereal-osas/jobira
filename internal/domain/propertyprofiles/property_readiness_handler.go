package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

var ErrPropertyReadinessSubscriptionRequired = errors.New("property readiness subscription required")

func propertyReadinessTierAllowed(tier string) bool {
	return tier == "standard" || tier == "premium"
}

func (r *SQLRepository) AuthorizePropertyReadinessAccess(
	ctx context.Context,
	ownerID uint,
) error {
	if ownerID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  false,
	})

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := authorizePropertyReadiness(
		ctx, tx, ownerID,
	); err != nil {
		return err
	}

	tier, err := subscriptionaccess.ResolveAccountSubscriptionTier(
		ctx, tx, ownerID,
	)

	if err != nil {
		return err
	}

	if !propertyReadinessTierAllowed(tier) {
		return ErrPropertyReadinessSubscriptionRequired
	}

	return tx.Commit()
}

type PropertyReadinessHandler struct {
	repo *SQLRepository
}

func NewPropertyReadinessHandler(
	repo *SQLRepository,
) *PropertyReadinessHandler {
	return &PropertyReadinessHandler{repo: repo}
}

func propertyReadinessError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, 400, "invalid property readiness request")

	case errors.Is(err, ErrPropertyNotFound):
		response.Error(w, 404, "property portfolio not found")

	case errors.Is(err, ErrPropertyReadinessSubscriptionRequired):
		response.Error(w, 403, "active subscription required")

	default:
		response.Error(w, 500, "property readiness unavailable")
	}
}

func (h *PropertyReadinessHandler) serve(
	w http.ResponseWriter,
	r *http.Request,
	schedule bool,
) {
	w.Header().Set("Cache-Control", "no-store")

	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	if h == nil || h.repo == nil {
		response.Error(w, 503, "property readiness unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 10*time.Second,
	)
	defer cancel()

	if err := h.repo.AuthorizePropertyReadinessAccess(
		ctx, actor.UserID,
	); err != nil {
		propertyReadinessError(w, err)
		return
	}

	var result any

	if schedule {
		result, err = h.repo.GetPropertyReadinessSchedule(
			ctx, actor.UserID,
		)
	} else {
		result, err = h.repo.GetPropertyReadinessDashboard(
			ctx, actor.UserID,
		)
	}

	if err != nil {
		propertyReadinessError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func RegisterPropertyReadinessRoutes(
	r chi.Router,
	h *PropertyReadinessHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/property-readiness/me", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Get("/dashboard", func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			h.serve(w, r, false)
		})

		r.Get("/schedule", func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			h.serve(w, r, true)
		})
	})
}
