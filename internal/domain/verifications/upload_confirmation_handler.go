package verifications

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/platform/kycstorage"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type KYCUploadConfirmer interface {
	ConfirmMine(
		ctx context.Context,
		userID uint,
		uploadID uint,
	) error

	ConfirmForCompany(
		ctx context.Context,
		companyID uint,
		submittedBy uint,
		uploadID uint,
	) error
}

type KYCUploadConfirmationHandler struct {
	service KYCUploadConfirmer
}

func NewKYCUploadConfirmationHandler(
	service KYCUploadConfirmer,
) *KYCUploadConfirmationHandler {
	return &KYCUploadConfirmationHandler{service: service}
}

type confirmKYCUploadRequest struct {
	UploadID uint `json:"upload_id"`
}

func (h *KYCUploadConfirmationHandler) ConfirmMine(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil || currentUser.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	req, ok := decodeKYCUploadConfirmationRequest(w, r)
	if !ok {
		return
	}

	if h == nil || h.service == nil {
		response.Error(w, http.StatusServiceUnavailable, "KYC confirmation unavailable")
		return
	}

	err = h.service.ConfirmMine(
		r.Context(),
		currentUser.UserID,
		req.UploadID,
	)

	writeKYCUploadConfirmationResult(w, err)
}

func (h *KYCUploadConfirmationHandler) ConfirmForCompany(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil || currentUser.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := parseIDParam(r, "companyID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid company id")
		return
	}

	req, ok := decodeKYCUploadConfirmationRequest(w, r)
	if !ok {
		return
	}

	if h == nil || h.service == nil {
		response.Error(w, http.StatusServiceUnavailable, "KYC confirmation unavailable")
		return
	}

	err = h.service.ConfirmForCompany(
		r.Context(),
		companyID,
		currentUser.UserID,
		req.UploadID,
	)

	writeKYCUploadConfirmationResult(w, err)
}

func decodeKYCUploadConfirmationRequest(
	w http.ResponseWriter,
	r *http.Request,
) (confirmKYCUploadRequest, bool) {
	var req confirmKYCUploadRequest

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid confirmation request")
		return req, false
	}

	var extra any
	if err := decoder.Decode(&extra); err == nil {
		response.Error(w, http.StatusBadRequest, "multiple JSON values")
		return req, false
	} else if !errors.Is(err, io.EOF) {
		response.Error(w, http.StatusBadRequest, "invalid trailing JSON")
		return req, false
	}

	if req.UploadID == 0 {
		response.Error(w, http.StatusBadRequest, "upload_id required")
		return req, false
	}

	return req, true
}

func writeKYCUploadConfirmationResult(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, kycstorage.ErrInvalidUploadRecord),
		errors.Is(err, kycstorage.ErrInvalidDocument):
		response.Error(w, http.StatusBadRequest, "invalid KYC confirmation")

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")

	case errors.Is(err, kycstorage.ErrUploadTransition):
		response.Error(w, http.StatusConflict, "upload cannot be confirmed")

	case errors.Is(err, kycstorage.ErrDocumentNotVerified):
		response.Error(w, http.StatusUnprocessableEntity, "document verification failed")

	case errors.Is(err, kycstorage.ErrPendingUploadNotFound):
		response.Error(w, http.StatusNotFound, "upload not found")

	case errors.Is(err, ErrKYCUploadNotConfigured),
		errors.Is(err, kycstorage.ErrNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "KYC confirmation unavailable")

	case err != nil:
		response.Error(w, http.StatusInternalServerError, "could not confirm KYC upload")

	default:
		response.JSON(w, http.StatusOK, map[string]string{
			"status": "verified",
		})
	}
}
