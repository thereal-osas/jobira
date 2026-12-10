package recruitment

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
	confirmation *HiringConfirmationService
}

func NewHandler(confirmation *HiringConfirmationService) *Handler {
	return &Handler{confirmation: confirmation}
}

type confirmHireRequest struct {
	CompanyID      uint           `json:"company_id"`
	EmploymentType EmploymentType `json:"employment_type"`
}

func (h *Handler) ConfirmHire(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	applicationID, err := strconv.ParseUint(
		chi.URLParam(r, "applicationID"), 10, 32,
	)
	if err != nil || applicationID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid application id")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req confirmHireRequest
	if err := decoder.Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	var extra json.RawMessage
	err = decoder.Decode(&extra)

	if err == nil {
		response.Error(w, http.StatusBadRequest, "request must contain one JSON object")
		return
	}

	if !errors.Is(err, io.EOF) {
		response.Error(w, http.StatusBadRequest, "invalid trailing JSON")
		return
	}

	if req.CompanyID == 0 ||
		!IsEligibleEmploymentType(string(req.EmploymentType)) {
		response.Error(w, http.StatusBadRequest, "invalid company id or employment type")
		return
	}

	if h == nil || h.confirmation == nil {
		response.Error(w, http.StatusServiceUnavailable, "hiring confirmation unavailable")
		return
	}

	result, err := h.confirmation.ConfirmHire(
		r.Context(),
		uint(applicationID),
		req.CompanyID,
		currentUser.UserID,
		req.EmploymentType,
	)

	switch {
	case errors.Is(err, ErrInvalidOutcome):
		response.Error(w, http.StatusBadRequest, "invalid hiring confirmation")
	case errors.Is(err, ErrHireNotConfirmable):
		response.Error(w, http.StatusConflict, "hire cannot be confirmed")
	case errors.Is(err, ErrHiringForbidden):
		response.Error(w, http.StatusForbidden, "not authorised to confirm hire")
	case errors.Is(err, ErrCompanyNotFound):
		response.Error(w, http.StatusNotFound, "hiring company not found")
	case errors.Is(err, ErrConfirmationNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "hiring confirmation unavailable")
	case err != nil:
		response.Error(w, http.StatusInternalServerError, "unable to confirm hire")
	default:
		response.JSON(w, http.StatusCreated, result)
	}

}
