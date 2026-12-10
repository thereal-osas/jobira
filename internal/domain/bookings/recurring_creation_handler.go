package bookings

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func (h *Handler) CreateRecurring(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateRecurringBookingRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.service.CreateRecurring(
		r.Context(),
		currentUser.UserID,
		req,
	)

	switch {
	case errors.Is(err, ErrInvalidInput), errors.Is(err, ErrInvalidRecurringSchedule), errors.Is(err, ErrRecurringScheduleTooLong):
		response.Error(w, http.StatusBadRequest, err.Error())
		return

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())
		return

	case errors.Is(err, ErrBookingNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
		return

	case errors.Is(err, ErrBookingConflict),
		errors.Is(err, ErrBookingExists),
		errors.Is(err, ErrInvalidStatus):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case err != nil:
		response.Error(w, http.StatusInternalServerError, "recurring booking creation failed")
		return
	}

	response.JSON(w, http.StatusCreated, result)
}
