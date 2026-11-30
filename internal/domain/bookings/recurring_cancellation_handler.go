package bookings

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type CancelRecurringBookingRequest struct {
	Reason string `json:"reason"`
}

func (h *Handler) CancelRecurring(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	seriesID, err := parseIDParam(r, "seriesID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid recurring series id")
		return
	}

	var req CancelRecurringBookingRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.service.CancelRecurring(
		r.Context(),
		seriesID,
		currentUser.UserID,
		currentUser.Role,
		req.Reason,
	)

	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, err.Error())
		return

	case errors.Is(err, ErrBookingNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
		return

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())
		return

	case errors.Is(err, ErrBookingConflict):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case err != nil:
		response.Error(w, http.StatusInternalServerError, "recurring cancellation failed")
		return
	}

	response.JSON(w, http.StatusOK, result)
}
