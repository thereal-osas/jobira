package companyaccounts

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type SmallTeamIntelligenceHandler struct {
	repo      *SQLRepository
	validator DuoBookingSlotValidator
	conflicts DuoBookingConflictChecker
}

func NewSmallTeamIntelligenceHandler(
	repo *SQLRepository,
	validator DuoBookingSlotValidator,
	conflicts DuoScheduleConflictRepository,
) *SmallTeamIntelligenceHandler {
	return &SmallTeamIntelligenceHandler{
		repo:      repo,
		validator: validator,
		conflicts: duoScheduleConflictAdapter{
			repo: conflicts,
		},
	}
}

func smallTeamIntelligenceError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, ErrSmallTeamSubscriptionRequired):
		response.Error(w, 403,
			"Small Team intelligence requires Standard or Premium access")

	case errors.Is(err, ErrForbidden):
		response.Error(w, 403, "access forbidden")

	case errors.Is(err, ErrInvalidInput):
		response.Error(w, 400, "invalid request")

	default:
		response.Error(w, 500,
			"Small Team intelligence unavailable")
	}
}

func (h *SmallTeamIntelligenceHandler) Dashboard(
	w http.ResponseWriter,
	r *http.Request,
) {
	companyID, requesterID, ok :=
		duoRequestIdentity(w, r)

	if !ok {
		return
	}

	if err := h.repo.AuthorizeSmallTeamIntelligence(
		r.Context(), companyID, requesterID,
	); err != nil {
		smallTeamIntelligenceError(w, err)
		return
	}

	result, err := h.repo.GetSmallTeamPerformanceDashboard(
		r.Context(), companyID, requesterID,
	)

	if err != nil {
		smallTeamIntelligenceError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func (h *SmallTeamIntelligenceHandler) Capacity(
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

	required, requiredErr := strconv.Atoi(
		r.URL.Query().Get("required_members"),
	)

	if startErr != nil ||
		endErr != nil ||
		requiredErr != nil ||
		required <= 0 ||
		!end.After(start) ||
		!start.After(time.Now()) {
		response.Error(w, 400,
			"invalid capacity request")
		return
	}

	if err := h.repo.AuthorizeSmallTeamIntelligence(
		r.Context(), companyID, requesterID,
	); err != nil {
		smallTeamIntelligenceError(w, err)
		return
	}

	result, err := h.repo.GetSmallTeamCapacity(
		r.Context(),
		companyID,
		requesterID,
		h.validator,
		h.conflicts,
		start,
		end,
		required,
	)

	if err != nil {
		smallTeamIntelligenceError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func RegisterSmallTeamIntelligenceRoutes(
	r chi.Router,
	h *SmallTeamIntelligenceHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route(
		"/small-team-intelligence/{companyID}",
		func(r chi.Router) {
			r.Use(authMiddleware)

			r.Get("/dashboard", h.Dashboard)
			r.Get("/capacity", h.Capacity)
		},
	)
}
