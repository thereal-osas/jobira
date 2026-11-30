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

type KYCUploadTicketCreator interface {
	CreateMine(
		ctx context.Context,
		userID uint,
		contentType string,
		sizeBytes int64,
	) (*KYCUploadTicketResult, error)

	CreateForCompany(
		ctx context.Context,
		companyID uint,
		submittedBy uint,
		contentType string,
		sizeBytes int64,
	) (*KYCUploadTicketResult, error)
}

type KYCUploadTicketHandler struct {
	service KYCUploadTicketCreator
}

func NewKYCUploadTicketHandler(
	service KYCUploadTicketCreator,
) *KYCUploadTicketHandler {
	return &KYCUploadTicketHandler{service: service}
}

type createKYCUploadTicketRequest struct {
	ContentType string `json:"content_type"`
	SizeBytes   int64  `json:"size_bytes"`
}

func (h *KYCUploadTicketHandler) CreateMine(
	w http.ResponseWriter,
	r *http.Request,
) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil || currentUser.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	req, ok := decodeKYCUploadTicketRequest(w, r)
	if !ok {
		return
	}

	if h == nil || h.service == nil {
		response.Error(w, http.StatusServiceUnavailable, "KYC uploads unavailable")
		return
	}

	ticket, err := h.service.CreateMine(
		r.Context(),
		currentUser.UserID,
		req.ContentType,
		req.SizeBytes,
	)
	writeKYCUploadTicketResult(w, ticket, err)
}

func (h *KYCUploadTicketHandler) CreateForCompany(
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

	req, ok := decodeKYCUploadTicketRequest(w, r)
	if !ok {
		return
	}

	if h == nil || h.service == nil {
		response.Error(w, http.StatusServiceUnavailable, "KYC uploads unavailable")
		return
	}

	ticket, err := h.service.CreateForCompany(
		r.Context(),
		companyID,
		currentUser.UserID,
		req.ContentType,
		req.SizeBytes,
	)
	writeKYCUploadTicketResult(w, ticket, err)
}

func decodeKYCUploadTicketRequest(
	w http.ResponseWriter,
	r *http.Request,
) (createKYCUploadTicketRequest, bool) {
	var req createKYCUploadTicketRequest

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid upload request")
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

	return req, true
}

func writeKYCUploadTicketResult(
	w http.ResponseWriter,
	ticket *KYCUploadTicketResult,
	err error,
) {
	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, kycstorage.ErrInvalidDocument),
		errors.Is(err, kycstorage.ErrInvalidObjectKey):
		response.Error(w, http.StatusBadRequest, "invalid KYC upload request")

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")

	case errors.Is(err, ErrKYCUploadNotConfigured),
		errors.Is(err, kycstorage.ErrNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "KYC uploads unavailable")

	case err != nil:
		response.Error(w, http.StatusInternalServerError, "could not create KYC upload ticket")

	case ticket == nil:
		response.Error(w, http.StatusInternalServerError, "invalid KYC upload ticket")

	default:
		response.JSON(w, http.StatusOK, ticket)
	}
}
