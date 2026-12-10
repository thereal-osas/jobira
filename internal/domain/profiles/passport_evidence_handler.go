package profiles

import (
	"encoding/json"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
	"io"
	"net/http"
)

func passportDecodeRequest(
	w http.ResponseWriter,
	r *http.Request,
	destination interface{},
) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 32768)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(destination); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request")
		return false
	}
	if err := decoder.Decode(new(any)); err != io.EOF {
		response.Error(w, http.StatusBadRequest, "invalid request")
		return false
	}

	return true
}

func (h *PassportHandler) SubmitExperience(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req PassportExperienceRequest

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	id, err := h.repo.SubmitExperience(
		r.Context(), user.UserID, req,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"id":     id,
		"status": "pending",
	})
}

func (h *PassportHandler) SubmitReference(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req PassportReferenceRequest

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	id, err := h.repo.SubmitReference(
		r.Context(), user.UserID, req,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"id":     id,
		"status": "pending",
	})
}

func (h *PassportHandler) HistoricalRewards(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.repo.GetVerifiedHistoricalRewards(
		r.Context(), user.UserID,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *PassportHandler) CreatePortfolioProject(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var req PassportPortfolioProjectRequest

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	id, err := h.repo.CreatePortfolioProject(
		r.Context(), user.UserID, req,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, map[string]interface{}{
		"id":     id,
		"status": "pending",
	})
}
