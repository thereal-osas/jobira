package propertyprofiles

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

func propertyRequesterID(r *http.Request) (uint, error) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil || currentUser.UserID == 0 {
		return 0, ErrForbidden
	}
	return currentUser.UserID, nil
}

func propertyIDParam(r *http.Request, name string) (uint, error) {
	value, err := strconv.ParseUint(chi.URLParam(r, name), 10, 64)
	if err != nil || value == 0 || value > uint64(^uint(0)) {
		return 0, ErrInvalidInput
	}
	return uint(value), nil
}

func decodePropertyRequest(r *http.Request) (CreatePropertyRequest, error) {
	var req CreatePropertyRequest

	decoder := json.NewDecoder(io.LimitReader(r.Body, 64*1024))
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&req); err != nil {
		return req, ErrInvalidInput
	}

	var extra interface{}
	if err := decoder.Decode(&extra); err != nil {
		if !errors.Is(err, io.EOF) {
			return req, ErrInvalidInput
		}
	} else {
		return req, ErrInvalidInput
	}

	return req, nil
}

func writePropertyError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, "invalid property request")
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, ErrPropertyNotFound),
		errors.Is(err, ErrCompanyNotFound):
		response.Error(w, http.StatusNotFound, "property not found")
	case errors.Is(err, ErrPropertyLimitReached):
		response.Error(w, http.StatusConflict, "property allowance exhausted")
	case errors.Is(err, ErrPropertyInactive):
		response.Error(w, http.StatusConflict, "property is archived")
	default:
		response.Error(w, http.StatusInternalServerError, "internal server error")
	}
}

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	requesterID, err := propertyRequesterID(r)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	req, err := decodePropertyRequest(r)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	property, err := h.service.Create(r.Context(), requesterID, req)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, property)
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	requesterID, err := propertyRequesterID(r)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	properties, err := h.service.ListMine(r.Context(), requesterID)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	if properties == nil {
		properties = []Property{}
	}

	response.JSON(w, http.StatusOK, properties)
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	requesterID, err := propertyRequesterID(r)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	propertyID, err := propertyIDParam(r, "propertyID")
	if err != nil {
		writePropertyError(w, err)
		return
	}

	property, err := h.service.GetByID(r.Context(), requesterID, propertyID)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, property)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	requesterID, err := propertyRequesterID(r)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	propertyID, err := propertyIDParam(r, "propertyID")
	if err != nil {
		writePropertyError(w, err)
		return
	}

	req, err := decodePropertyRequest(r)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	property, err := h.service.Update(
		r.Context(), requesterID, propertyID, req,
	)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, property)
}

func (h *Handler) Archive(w http.ResponseWriter, r *http.Request) {
	requesterID, err := propertyRequesterID(r)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	propertyID, err := propertyIDParam(r, "propertyID")
	if err != nil {
		writePropertyError(w, err)
		return
	}

	if err := h.service.Archive(
		r.Context(), requesterID, propertyID,
	); err != nil {
		writePropertyError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "property archived",
	})
}

func (h *Handler) ListCompany(w http.ResponseWriter, r *http.Request) {
	requesterID, err := propertyRequesterID(r)
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := propertyIDParam(r, "companyID")
	if err != nil {
		writePropertyError(w, err)
		return
	}

	properties, err := h.service.ListCompany(
		r.Context(),
		requesterID,
		companyID,
	)
	if err != nil {
		writePropertyError(w, err)
		return
	}

	if properties == nil {
		properties = []Property{}
	}

	response.JSON(w, http.StatusOK, properties)
}
