package profilemedia

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type FinalizeMediaService interface {
	ForUser(ctx context.Context, userID uint, req FinalizeMediaRequest) (*ProfileMedia, error)
	ForCompany(ctx context.Context, userID uint, companyID uint, req FinalizeMediaRequest) (*ProfileMedia, error)
}

type FinalizeHandler struct {
	service FinalizeMediaService
}

func NewFinalizeHandler(service FinalizeMediaService) *FinalizeHandler {
	return &FinalizeHandler{service: service}
}

func (h *FinalizeHandler) FinalizeMine(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	req, ok := decodeFinalizeRequest(w, r)
	if !ok {
		return
	}

	if h == nil || h.service == nil {
		response.Error(w, http.StatusServiceUnavailable, "media uploads unavailable")
		return
	}

	media, err := h.service.ForUser(
		r.Context(),
		currentUser.UserID,
		req,
	)
	if handleFinalizeError(w, err) {
		return
	}

	response.JSON(w, http.StatusOK, media)
}

func (h *FinalizeHandler) FinalizeForCompany(w http.ResponseWriter, r *http.Request) {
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

	req, ok := decodeFinalizeRequest(w, r)
	if !ok {
		return
	}

	if h == nil || h.service == nil {
		response.Error(w, http.StatusServiceUnavailable, "media uploads unavailable")
		return
	}

	media, err := h.service.ForCompany(
		r.Context(),
		currentUser.UserID,
		companyID,
		req,
	)
	if handleFinalizeError(w, err) {
		return
	}

	response.JSON(w, http.StatusOK, media)
}

func decodeFinalizeRequest(w http.ResponseWriter, r *http.Request) (FinalizeMediaRequest, bool) {
	var req FinalizeMediaRequest

	r.Body = http.MaxBytesReader(w, r.Body, 4096)
	defer r.Body.Close()

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid finalized request")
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

	if err := validateFinalizeRequest(req); err != nil {
		response.Error(w, http.StatusBadRequest, err.Error())
		return req, false
	}

	return req, true
}

func handleFinalizeError(w http.ResponseWriter, err error) bool {
	if err == nil {
		return false
	}

	switch {
	case errors.Is(err, ErrInvalidInput),
		errors.Is(err, ErrInvalidMediaType),
		errors.Is(err, mediaupload.ErrInvalidUpload),
		errors.Is(err, mediaupload.ErrInvalidImage),
		errors.Is(err, mediaupload.ErrVersionRequired):
		response.Error(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, Errforbidden):
		response.Error(w, http.StatusForbidden, "forbidden")

	case errors.Is(err, ErrMediaNotFound),
		errors.Is(err, ErrCompanyNotFound):
		response.Error(w, http.StatusNotFound, "not found")

	case errors.Is(err, ErrProfilePhotoLimitReached),
		errors.Is(err, ErrPortfolioLimitReached),
		errors.Is(err, ErrPricingLimitReached),
		errors.Is(err, ErrCompanyLogoLimitReached):
		response.Error(w, http.StatusConflict, err.Error())

	case errors.Is(err, ErrUploadNotConfigured),
		errors.Is(err, mediaupload.ErrNotConfigured):
		response.Error(w, http.StatusServiceUnavailable, "media uploads unavailable")

	default:
    log.Printf("profile media finalization failed: %v", err)
    response.Error(
        w,
        http.StatusInternalServerError,
        "could not finalize media",
    )
	}

	return true
}
