package accountclosure

import (
	"context"
	"errors"
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type RequestRepository interface {
	Request(context.Context, uint) (State, error)
}

type Handler struct {
	repo RequestRepository
}

func NewHandler(repo RequestRepository) *Handler {
	return &Handler{repo: repo}
}

func (h *Handler) RequestClosure(w http.ResponseWriter, r *http.Request) {
	actor, err := identity.FromContext(r.Context())
	if err != nil || actor.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	state, err := h.repo.Request(r.Context(), actor.UserID)
	if err != nil {
		switch {
		case errors.Is(err, ErrAccountNotFound):
			response.Error(w, http.StatusNotFound, "account not found")
		case errors.Is(err, ErrInvalidState):
			response.Error(w, http.StatusConflict, "account closure unavailable")
		default:
			response.Error(w, http.StatusInternalServerError, "account closure request failed")
		}
		return
	}

	response.JSON(w, http.StatusAccepted, struct {
		AccountStatus State `json:"account_status"`
	}{
		AccountStatus: state,
	})
}
