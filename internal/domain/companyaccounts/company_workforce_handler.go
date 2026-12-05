package companyaccounts

import (
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type CompanyWorkforceHandler struct {
	repo      *SQLRepository
	validator DuoBookingSlotValidator
	conflicts DuoBookingConflictChecker
}

func NewCompanyWorkforceHandler(
	repo *SQLRepository,
	validator DuoBookingSlotValidator,
	conflicts DuoScheduleConflictRepository,
) *CompanyWorkforceHandler {
	return &CompanyWorkforceHandler{
		repo:      repo,
		validator: validator,
		conflicts: duoScheduleConflictAdapter{
			repo: conflicts,
		},
	}
}

func companyWorkforceError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, ErrCompanyWorkforceSubscriptionRequired):
		response.Error(w, 403,
			"Company workforce intelligence requires Standard or Premium access")

	case errors.Is(err, ErrForbidden):
		response.Error(w, 403, "access forbidden")

	case errors.Is(err, ErrInvalidInput):
		response.Error(w, 400, "invalid request")

	default:
		response.Error(w, 500,
			"Company workforce intelligence unavailable")
	}
}

func (h *CompanyWorkforceHandler) Dashboard(
	w http.ResponseWriter,
	r *http.Request,
) {
	companyID, requesterID, ok :=
		duoRequestIdentity(w, r)

	if !ok {
		return
	}

	if err := h.repo.AuthorizeCompanyWorkforce(
		r.Context(), companyID, requesterID,
	); err != nil {
		companyWorkforceError(w, err)
		return
	}

	result, err := h.repo.GetCompanyWorkforceDashboard(
		r.Context(), companyID, requesterID,
	)

	if err != nil {
		companyWorkforceError(w, err)
		return
	}

	seatLimit, err := h.repo.GetCleanerSeatLimit(
		r.Context(), companyID,
	)

	if err != nil {
		companyWorkforceError(w, err)
		return
	}

	remaining := seatLimit - result.InternalSeatsUsed
	if remaining < 0 {
		remaining = 0
	}

	response.JSON(w, 200, struct {
		CompanyWorkforceDashboard
		InternalSeatLimit      int  `json:"internal_seat_limit"`
		RemainingInternalSeats int  `json:"remaining_internal_seats"`
		OverInternalSeatLimit  bool `json:"over_internal_seat_limit"`
	}{
		CompanyWorkforceDashboard: result,
		InternalSeatLimit:         seatLimit,
		RemainingInternalSeats:    remaining,
		OverInternalSeatLimit:     result.InternalSeatsUsed > seatLimit,
	})
}

func (h *CompanyWorkforceHandler) Capacity(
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

	if err := h.repo.AuthorizeCompanyWorkforce(
		r.Context(), companyID, requesterID,
	); err != nil {
		companyWorkforceError(w, err)
		return
	}

	result, err := h.repo.GetCompanyWorkforceCapacity(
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
		companyWorkforceError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func (h *CompanyWorkforceHandler) TalentPool(
	w http.ResponseWriter,
	r *http.Request,
) {
	companyID, requesterID, ok :=
		duoRequestIdentity(w, r)

	if !ok {
		return
	}

	result, err := h.repo.GetCompanyTalentPoolIntelligence(
		r.Context(), companyID, requesterID,
	)

	if err != nil {
		companyWorkforceError(w, err)
		return
	}

	response.JSON(w, 200, result)
}
func RegisterCompanyWorkforceRoutes(
	r chi.Router,
	h *CompanyWorkforceHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route(
		"/company-workforce/{companyID}",
		func(r chi.Router) {
			r.Use(authMiddleware)

			r.Get("/dashboard", h.Dashboard)
			r.Get("/capacity", h.Capacity)
			r.Get("/talent-pool", h.TalentPool)
		},
	)
}
