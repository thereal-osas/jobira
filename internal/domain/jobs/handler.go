package jobs

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	subscriptionaccess "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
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

func (h *Handler) Create(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req CreateJobRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	if key := r.Header.Get("Idempotency-Key"); key != "" {
		req.IdempotencyKey = &key
	}

	createdJob, err := h.service.Create(r.Context(), currentUser.UserID, req)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrIdempotencyConflict) {
		response.Error(
			w,
			http.StatusConflict,
			"idempotency key already used for a different job request",
		)
		return
	}

	if errors.Is(err, subscriptionaccess.ErrDailyJobPostLimit) {
		response.Error(
			w,
			http.StatusForbidden, "You have reached today's free job post limit, Upgrade or pay per post to continue posting",
		)
		return
	}

	// The total free-post limit (pending decision #13) is a limit, not a
	// server error, so the client can offer an upgrade or pay-per-post.
	if errors.Is(err, usagedomain.ErrJobPostLimitReached) ||
		errors.Is(err, subscriptionaccess.ErrJobPostLimitReached) {
		response.Error(w, http.StatusForbidden, "You have reached your free job post limit. Upgrade or pay per post to continue posting.")
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}
	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusCreated, createdJob)
}

func (h *Handler) Duplicate(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := parseIDParam(r, "id")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid job id")
		return
	}

	var duplicatedJob *Job

	key := r.Header.Get("Idempotency-Key")

	if key != "" {
		duplicatedJob, err = h.service.Duplicate(
			r.Context(),
			id,
			currentUser.UserID,
			key,
		)
	} else {
		duplicatedJob, err = h.service.Duplicate(
			r.Context(),
			id,
			currentUser.UserID,
		)
	}

	if errors.Is(err, ErrJobNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrForbidden) {
		response.Error(w, http.StatusForbidden, err.Error())
		return
	}

	if errors.Is(err, ErrIdempotencyConflict) {
		response.Error(w, http.StatusConflict, err.Error())
		return
	}

	if errors.Is(err, subscriptionaccess.ErrDailyJobPostLimit) {
		response.Error(
			w,
			http.StatusForbidden,
			"You have reached today's free job post limit, Upgrade or pay per post to continue posting",
		)
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(
		w,
		http.StatusCreated,
		duplicatedJob,
	)
}

func (h *Handler) GetByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid job id")
		return
	}

	foundJob, err := h.service.GetByID(r.Context(), id)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, publicJob(*foundJob))
}

func (h *Handler) List(w http.ResponseWriter, r *http.Request) {
	var page Page

	for name, target := range map[string]*int{"limit": &page.Limit, "offset": &page.Offset} {
		raw := r.URL.Query().Get(name)
		if raw == "" {
			continue
		}

		value, err := strconv.Atoi(raw)
		if err != nil {
			response.Error(w, http.StatusBadRequest, "invalid "+name+" value")
			return
		}

		*target = value
	}

	jobs, err := h.service.List(r.Context(), page)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, publicJobs(jobs))
}

func (h *Handler) ListMine(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	jobs, err := h.service.ListByClientID(r.Context(), currentUser.UserID)
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, jobs)
}

func (h *Handler) Update(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := parseIDParam(r, "id")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid")
		return
	}

	var req UpdateJobRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updatedJob, err := h.service.Update(r.Context(), id, currentUser.UserID, currentUser.Role, req)

	if errors.Is(err, ErrConcurrentJobUpdate) {
		response.Error(
			w,
			http.StatusConflict,
			ErrConcurrentJobUpdate.Error(),
		)
		return
	}
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrJobNotFound) {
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

	response.JSON(w, http.StatusOK, updatedJob)
}

func (h *Handler) ChangeStatus(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := parseIDParam(r, "id")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid job id")
		return
	}

	var req UpdateJobStatusRequest

	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return
	}

	updatedJob, err := h.service.ChangeStatus(
		r.Context(),
		id,
		currentUser.UserID,
		currentUser.Role,
		req.Status,
	)

	if errors.Is(err, ErrJobNotFound) {
		response.Error(w, http.StatusNotFound, err.Error())
		return
	}

	if errors.Is(err, ErrConcurrentJobUpdate) {
		response.Error(
			w,
			http.StatusConflict,
			ErrConcurrentJobUpdate.Error(),
		)
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrInvalidStatusTransition) {
		response.Error(w, http.StatusConflict, err.Error())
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

	response.JSON(w, http.StatusOK, updatedJob)

}

func (h *Handler) Delete(w http.ResponseWriter, r *http.Request) {
	currentUser, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := parseIDParam(r, "id")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid job id")
		return
	}

	err = h.service.Delete(r.Context(), id, currentUser.UserID, currentUser.Role)

	if errors.Is(err, ErrJobPaymentHistoryProtected) {
		response.Error(
			w,
			http.StatusConflict,
			ErrJobPaymentHistoryProtected.Error(),
		)
		return
	}
	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if errors.Is(err, ErrJobNotFound) {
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

	response.JSON(w, http.StatusOK, map[string]string{
		"message": "job deleted",
	})
}

func parseIDParam(r *http.Request, name string) (uint, error) {
	rawID := chi.URLParam(r, name)

	ParsedID, err := strconv.ParseUint(rawID, 10, 64)
	if err != nil {
		return 0, err
	}

	return uint(ParsedID), nil
}

func (h *Handler) GetPublicByID(w http.ResponseWriter, r *http.Request) {
	id, err := parseIDParam(r, "id")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid job id")
		return
	}

	foundJob, err := h.service.GetPublicByID(r.Context(), id)
	if errors.Is(err, ErrJobNotFound) {
		response.Error(w, http.StatusNotFound, "job not found")
		return
	}

	if errors.Is(err, ErrInvalidInput) {
		response.Error(w, http.StatusBadRequest, err.Error())
		return
	}

	if err != nil {
		response.Error(w, http.StatusInternalServerError, err.Error())
		return
	}

	response.JSON(w, http.StatusOK, publicJob(*foundJob))
}
