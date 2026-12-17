package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Handler struct {
	service  *Service
	guard    *loginGuard
	clientIP func(*http.Request) string
}

func NewHandler(service *Service) *Handler {
	return &Handler{
		service:  service,
		guard:    newLoginGuard(),
		clientIP: func(r *http.Request) string { return r.RemoteAddr },
	}
}

// SetClientIP sets how a visitor's address is found behind a proxy.
func (h *Handler) SetClientIP(resolve func(*http.Request) string) {
	if resolve != nil {
		h.clientIP = resolve
	}
}

func (h *Handler) Register(w http.ResponseWriter, r *http.Request) {
	var req RegisterRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	result, err := h.service.Register(r.Context(), req)
	if err != nil {
		h.handleRegisterError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, result)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req LoginRequest

	if err := decodeJSON(r, &req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid requestbody")
		return
	}

	email := strings.ToLower(strings.TrimSpace(req.Email))
	clientIP := h.clientIP(r)

	if wait := h.guard.retryAfter(email, clientIP); wait > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(int(wait.Seconds())+1))
		response.Error(w, http.StatusTooManyRequests, "Too many wrong passwords. Please wait 15 minutes and try again.")
		return
	}

	result, err := h.service.Login(r.Context(), req)
	if errors.Is(err, ErrInvalidCredentials) {
		h.guard.recordFailure(email, clientIP)
	}
	if err != nil {
		h.handleLoginError(w, err)
		return
	}

	h.guard.recordSuccess(email, clientIP)

	response.JSON(w, http.StatusOK, result)
}

func decodeJSON(r *http.Request, dst any) error {
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	return decoder.Decode(dst)
}

func (h *Handler) handleRegisterError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrInvalidInput) ||
		errors.Is(err, ErrInvalidRole) ||
		errors.Is(err, ErrInvalidEmail) ||
		errors.Is(err, ErrInvalidName) ||
		errors.Is(err, ErrPasswordLength) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrEmailAlreadyInUse) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	response.Error(w, http.StatusInternalServerError, err.Error())
}

func (h *Handler) handleLoginError(w http.ResponseWriter, err error) {
	if errors.Is(err, ErrAccountFamilyConflict) {
		response.Error(w, http.StatusConflict, "account family selection is not permitted")
		return
	}
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrInvalidCredentials) {
		response.Error(w, http.StatusUnauthorized, err.Error())
		return
	}

	if errors.Is(err, ErrAccountSuspended) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	response.Error(w, http.StatusInternalServerError, err.Error())
}
