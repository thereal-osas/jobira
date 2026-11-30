package bookings

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{service: service}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	booking, err := h.service.Create(r.Context(), currentUser.UserID, req)
	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingExists) || errors.Is(err, ErrBookingConflict) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, "booking creation failed")
		return
	}

	response.JSON(w, http.StatusCreated, booking)
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	booking, err := h.service.GetByID(r.Context(), bookingID, currentUser.UserID, currentUser.Role)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookings, err := h.service.ListMine(r.Context(), currentUser.UserID)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, bookings)
}

func (h *Handler) Confirm(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var req ConfirmBookingRequest

	if r.Body != nil {
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil &&
			!errors.Is(err, io.EOF) {
			response.Error(w, http.StatusBadRequest, "invalid confirmation request")
			return
		}
	}

	booking, err := h.service.ConfirmWithProvider(
		r.Context(),
		bookingID,
		currentUser.UserID,
		currentUser.Role,
		req,
	)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	if errors.Is(err, ErrBookingConflict) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) Start(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	booking, err := h.service.Start(r.Context(), bookingID, currentUser.UserID, currentUser.Role)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) Complete(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	booking, err := h.service.Complete(r.Context(), bookingID, currentUser.UserID, currentUser.Role)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	if errors.Is(err, ErrBookingConflict) || errors.Is(err, ErrInvalidStatus) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) Cancel(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var req CancelBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	booking, err := h.service.Cancel(r.Context(), bookingID, currentUser.UserID, currentUser.Role, req)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	if errors.Is(err, ErrBookingConflict) || errors.Is(err, ErrInvalidStatus) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) ReportNoShow(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var req ReportNoShowRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	booking, err := h.service.ReportNoShow(
		r.Context(),
		bookingID,
		currentUser.UserID,
		currentUser.Role,
		req,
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

	case errors.Is(err, ErrInvalidStatus):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case errors.Is(err, ErrNoShowTooEarly):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case errors.Is(err, ErrNoShowAlreadyReported):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case err != nil:
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) RespondToNoShow(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var req RespondToNoShowRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	booking, err := h.service.RespondToNoShow(
		r.Context(),
		bookingID,
		currentUser.UserID,
		currentUser.Role,
		req,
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

	case errors.Is(err, ErrNoShowNotReported):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case errors.Is(err, ErrNoShowAlreadyReviewed):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case errors.Is(err, ErrNoShowResponseExists):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case err != nil:
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func (h *Handler) ReviewNoShow(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var req ReviewNoShowRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	booking, err := h.service.ReviewNoShow(
		r.Context(),
		bookingID,
		currentUser.UserID,
		currentUser.Role,
		req,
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

	case errors.Is(err, ErrNoShowNotReported):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case errors.Is(err, ErrNoShowAlreadyReviewed):
		response.Error(w, http.StatusConflict, err.Error())
		return

	case errors.Is(err, ErrInvalidNoShowDecision):
		response.Error(w, http.StatusBadRequest, err.Error())
		return

	case err != nil:
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}

func parseIDParam(r *http.Request, name string) (uint, error) {
	rawID := chi.URLParam(r, name)

	parseID, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil {
		return 0, err
	}

	return uint(parseID), nil
}

func (h *Handler) Close(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	bookingID, err := parseIDParam(r, "bookingID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid booking id")
		return
	}

	var req CloseBookingRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	booking, err := h.service.Close(r.Context(), bookingID, currentUser.UserID, currentUser.Role, req)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrBookingNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	if errors.Is(err, ErrBookingConflict) || errors.Is(err, ErrInvalidStatus) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, booking)
}
