package payg

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Handler struct {
	service *Service
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service: service,
	}
}

func (h *Handler) CreatePayment(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreatePaymentRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	payment, err := h.service.CreatePayment(
		r.Context(),
		req.JobID,
		currentUser.UserID,
		req.JobType,
	)

	if errors.Is(err, jobs.ErrForbidden) {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	if errors.Is(err, jobs.ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, "invalid job classification")
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrUnsupportedJob) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, ErrInvalidStatus) {
		response.Error(w, http.StatusConflict, "invalid payment status")
		return
	}

	if errors.Is(err, ErrInvalidPaymentIntent) {
		response.Error(w, http.StatusConflict, "payment already initiated")
		return
	}

	if errors.Is(err, ErrInvalidPayment) {
		response.Error(w, http.StatusBadRequest, "invalid posting payment")
		return
	}

	if errors.Is(err, ErrDuplicatePayment) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, payment)
}

func (h *Handler) CreateCheckoutSession(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateCheckoutSessionRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	session, err := h.service.CreateCheckoutSession(
		r.Context(),
		req.PaymentID,
		req.JobID,
		currentUser.UserID,
		req.JobType,
	)

	if errors.Is(err, jobs.ErrForbidden) {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	if errors.Is(err, jobs.ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, "invalid job classification")
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrUnsupportedJob) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}
	if errors.Is(err, ErrInvalidStatus) {
		response.Error(w, http.StatusConflict, "invalid payment status")
		return
	}

	if errors.Is(err, ErrInvalidPaymentIntent) {
		response.Error(w, http.StatusConflict, "payment already initiated")
		return
	}

	if errors.Is(err, ErrDuplicatePayment) {
		response.Error(w, http.StatusConflict, "checkout already exists")
		return
	}

	if errors.Is(err, ErrPaymentNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrInvalidPayment) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrCheckoutSessionError) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, CheckoutSesisonResponseDTO{
		URL:       session.URL,
		SessionID: session.SessionID,
	})
}

func (h *Handler) GetPostingFee(w http.ResponseWriter, r *http.Request) {
	jobType := r.URL.Query().Get("job_type")

	fee, err := h.service.GetPostingFee(
		r.Context(),
		jobType,
	)

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrUnsupportedJob) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, fee)
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	payments, err := h.service.ListMine(r.Context(), currentUser.UserID)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, payments)
}
