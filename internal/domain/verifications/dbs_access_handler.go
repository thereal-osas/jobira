package verifications

import (
	"errors"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type DBSAccessHandler struct {
	repo *SQLRepository
}

func NewDBSAccessHandler(repo *SQLRepository) *DBSAccessHandler {
	return &DBSAccessHandler{repo: repo}
}

func (h *DBSAccessHandler) GetSummary(
	w http.ResponseWriter,
	r *http.Request,
) {
	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	jobID, err := parseIDParam(r, "jobID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid job id")
		return
	}

	cleanerID, err := parseIDParam(r, "cleanerID")
	if err != nil {
		response.Error(w, http.StatusBadRequest, "invalid cleaner id")
		return
	}

	w.Header().Set("Cache-Control", "no-store")

	result, err := h.repo.GetJobDBSSummary(
		r.Context(), user.UserID, jobID, cleanerID,
	)

	switch {
	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, "forbidden")
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, "invalid input")
	case err != nil:
		response.Error(w, http.StatusInternalServerError, "DBS access failed")
	default:
		response.JSON(w, http.StatusOK, result)
	}
}

func RegisterDBSAccessRoutes(
	r chi.Router,
	h *DBSAccessHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.With(authMiddleware).Get(
		"/dbs/jobs/{jobID}/cleaners/{cleanerID}",
		h.GetSummary,
	)
}
