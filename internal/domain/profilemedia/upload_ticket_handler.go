package profilemedia

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type UploadTicketHandler struct {
	service *UploadTicketsService
}

func NewUploadTicketHandler(
	service *UploadTicketsService,
) *UploadTicketHandler {
	return &UploadTicketHandler{service: service}
}

func (h *UploadTicketHandler) CreateMine(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	req, ok := decodeUploadTicketRequest(w, r)
	if !ok {
		return
	}

	ticket, err := h.service.ForUser(
		r.Context(),
		currentUser.UserID,
		req,
	)
	if handleUploadTicketError(w, err) {
		return
	}

	response.JSON(w, http.StatusOK, ticket)
}

func (h *UploadTicketHandler) CreateForCompany(w http.ResponseWriter, r *http.Request) {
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

	req, ok := decodeUploadTicketRequest(w, r)
	if !ok {
		return
	}

	ticket, err := h.service.ForCompany(
		r.Context(),
		currentUser.UserID,
		companyID,
		req,
	)
	if handleUploadTicketError(w, err) {
		return
	}

	response.JSON(w, http.StatusOK, ticket)
}

func decodeUploadTicketRequest(w http.ResponseWriter, r *http.Request) (CreateUploadTicketRequest, bool) {
	var req CreateUploadTicketRequest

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

func handleUploadTicketError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}

	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, mediaupload.ErrInvalidUpload):
		response.Error(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, Errforbidden):
		response.Error(w, http.StatusForbidden, err.Error())

	case errors.Is(err, ErrUploadNotConfigured),
		errors.Is(err, mediaupload.ErrNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "media uploads unavailable")

	default:
		response.Error(w, http.StatusInternalServerError, "could not create upload ticket")
	}

	return true
}
