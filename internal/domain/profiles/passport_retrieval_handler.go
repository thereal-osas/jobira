package profiles

import (
	"net/http"
	"strconv"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func (h *PassportHandler) EvidenceOverview(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	result, err := h.repo.GetEvidenceOverview(
		r.Context(), user.UserID,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *PassportHandler) PendingReviews(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	limit, offset := 50, 0

	if value := r.URL.Query().Get("limit"); value != "" {
		limit, err = strconv.Atoi(value)
		if err != nil {
			passportError(w, ErrPassportInvalid)
			return
		}
	}

	if value := r.URL.Query().Get("offset"); value != "" {
		offset, err = strconv.Atoi(value)
		if err != nil {
			passportError(w, ErrPassportInvalid)
			return
		}
	}

	result, err := h.repo.GetPendingPassportReviews(
		r.Context(), user.UserID, limit, offset,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, map[string]interface{}{
		"items":  result,
		"limit":  limit,
		"offset": offset,
	})
}
