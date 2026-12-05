package companyaccounts

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type DuoScheduleConflictRepository interface {
	HasScheduleConflict(
		context.Context, uint, time.Time, time.Time, uint,
	) (bool, error)
}

type duoScheduleConflictAdapter struct {
	repo DuoScheduleConflictRepository
}

func (a duoScheduleConflictAdapter) HasScheduleConflict(
	ctx context.Context,
	cleanerID uint,
	start, end time.Time,
) (bool, error) {
	return a.repo.HasScheduleConflict(
		ctx, cleanerID, start, end, 0,
	)
}

type DuoIntelligenceHandler struct {
	repo      *SQLRepository
	validator DuoBookingSlotValidator
	conflicts DuoBookingConflictChecker
}

func NewDuoIntelligenceHandler(
	repo *SQLRepository,
	validator DuoBookingSlotValidator,
	conflicts DuoScheduleConflictRepository,
) *DuoIntelligenceHandler {
	return &DuoIntelligenceHandler{
		repo:      repo,
		validator: validator,
		conflicts: duoScheduleConflictAdapter{
			repo: conflicts,
		},
	}
}

func duoRequestIdentity(
	w http.ResponseWriter,
	r *http.Request,
) (uint, uint, bool) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())

	if err != nil || user.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return 0, 0, false
	}

	companyID, err := strconv.ParseUint(
		chi.URLParam(r, "companyID"),
		10, strconv.IntSize,
	)

	if err != nil || companyID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid workspace")
		return 0, 0, false
	}

	return uint(companyID), user.UserID, true
}

func duoIntelligenceError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, ErrDuoSubscriptionRequired):
		response.Error(
			w,
			http.StatusForbidden,
			"Duo intelligence requires Standard or Premium access",
		)
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "access forbidden")

	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, "invalid request")

	default:
		response.Error(
			w,
			http.StatusInternalServerError,
			"Duo intelligence unavailable",
		)
	}
}

func (h *DuoIntelligenceHandler) Dashboard(
	w http.ResponseWriter,
	r *http.Request,
) {
	companyID, requesterID, ok :=
		duoRequestIdentity(w, r)

	if !ok {
		return
	}

	if err := h.repo.AuthorizeDuoIntelligence(
		r.Context(), companyID, requesterID,
	); err != nil {
		duoIntelligenceError(w, err)
		return
	}

	result, err := h.repo.GetDuoPartnershipDashboard(
		r.Context(), companyID, requesterID,
	)

	if err != nil {
		duoIntelligenceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *DuoIntelligenceHandler) Availability(
	w http.ResponseWriter,
	r *http.Request,
) {
	companyID, requesterID, ok :=
		duoRequestIdentity(w, r)

	if !ok {
		return
	}

	start, startErr := time.Parse(
		time.RFC3339,
		r.URL.Query().Get("start_at"),
	)

	end, endErr := time.Parse(
		time.RFC3339,
		r.URL.Query().Get("end_at"),
	)

	if startErr != nil ||
		endErr != nil ||
		!end.After(start) ||
		!start.After(time.Now()) {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid booking period",
		)
		return
	}

	if err := h.repo.AuthorizeDuoIntelligence(
		r.Context(), companyID, requesterID,
	); err != nil {
		duoIntelligenceError(w, err)
		return
	}

	result, err := h.repo.GetEffectiveDuoAvailability(
		r.Context(),
		companyID,
		requesterID,
		h.validator,
		h.conflicts,
		start,
		end,
	)

	if err != nil {
		duoIntelligenceError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func RegisterDuoIntelligenceRoutes(
	r chi.Router,
	h *DuoIntelligenceHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route(
		"/duo-intelligence/{companyID}",
		func(r chi.Router) {
			r.Use(authMiddleware)

			r.Get("/dashboard", h.Dashboard)
			r.Get("/availability", h.Availability)
		},
	)
}
