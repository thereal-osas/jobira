package verifications

import (
	"encoding/json"
	"errors"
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

	var req CreateSecureVerificationRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.DocumentURL != "" || req.UploadID == 0 {
		response.Error(w, http.StatusBadRequest, "verified upload_id required; document_url is not accepted")
		return
	}

	request, err := h.service.CreateFromUploadID(
		r.Context(),
		currentUser.UserID,
		req.VerificationType,
		req.UploadID,
	)

	handleSecureVerificationCreateResult(w, request, err)
}

func (h *Handler) CreateCompanyVerification(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := parseIDParam(r, "companyID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid company id")
		return
	}

	var req CreateSecureVerificationRequest
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if req.DocumentURL != "" || req.UploadID == 0 {
		response.Error(w, http.StatusBadRequest, "verified upload_id required; document_url is not accepted")
		return
	}

	request, err := h.service.CreateCompanyFromUploadID(
		r.Context(),
		companyID,
		currentUser.UserID,
		req.VerificationType,
		req.UploadID,
	)

	handleSecureVerificationCreateResult(w, request, err)
}
func (h *Handler) ListCompanyVerifications(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := parseIDParam(r, "companyID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid company id")
		return
	}

	requests, err := h.service.ListByCompanyID(
		r.Context(),
		companyID,
		currentUser.UserID,
	)

	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, err.Error())
		return

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")
		return

	case err != nil:
		response.Error(w, http.StatusInternalServerError, "internal server error")
		return
	}

	if requests == nil {
		requests = []VerificationRequest{}
	}

	response.JSON(w, http.StatusOK, requests)
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	requestID, err := parseIDParam(r, "requestID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid verification request id")
		return
	}

	request, err := h.service.GetByID(r.Context(), requestID, currentUser.UserID, currentUser.Role)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrVerificationNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, request)
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	requests, err := h.service.ListMine(
		r.Context(),
		currentUser.UserID,
	)

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(
			w,
			http.StatusInternalServerError,
			err.Error(),
		)
		return
	}

	response.JSON(
		w,
		http.StatusOK,
		requests,
	)

}

func (h *Handler) ListAll(w http.ResponseWriter, r *http.Request) {
	requests, err := h.service.ListAll(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, requests)
}

func (h *Handler) ListPending(w http.ResponseWriter, r *http.Request) {
	requests, err := h.service.ListPending(r.Context())
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, requests)
}

func (h *Handler) Review(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	requestID, err := parseIDParam(r, "requestID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid verification request id")
		return
	}

	var req ReviewVerificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	request, err := h.service.Review(r.Context(), requestID, currentUser.UserID, req)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrInValidVerificationStatus) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrVerificationNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrVerificationAlreadyReviewed) {
		response.Error(
			w,
			http.StatusConflict,
			err.Error(),
		)
		return
	}

	if errors.Is(err, ErrVerificationExpired) {
		http.Error(w, ErrVerificationExpired.Error(), http.StatusBadRequest)
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, request)
}

func parseIDParam(r *http.Request, name string) (uint, error) {
	rawID := chi.URLParam(r, name)

	parsedID, err := strconv.ParseUint(
		rawID,
		10,
		64,
	)
	if err != nil || parsedID == 0 {
		return 0, ErrInvalidInput
	}

	return uint(parsedID), nil
}
