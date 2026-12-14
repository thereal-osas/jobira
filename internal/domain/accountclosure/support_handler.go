package accountclosure

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type SupportCompletionRepository interface {
	CompleteProtectedClosureByAdmin(
		context.Context, uint, uint, string,
	) (State, error)
}

type SupportHandler struct {
	repo SupportCompletionRepository
}

func NewSupportHandler(repo SupportCompletionRepository) *SupportHandler {
	return &SupportHandler{repo: repo}
}

func (h *SupportHandler) CompleteClosure(
	w http.ResponseWriter, r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())
	if err != nil || actor.UserID == 0 {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if actor.Role != "admin" {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	parsedID, err := strconv.ParseUint(
		chi.URLParam(r, "userID"), 10, strconv.IntSize,
	)
	if err != nil || parsedID == 0 {
		response.Error(w, http.StatusBadRequest, "invalid account ID")
		return
	}

	userID := uint(parsedID)
	if userID == actor.UserID {
		response.Error(w, http.StatusForbidden, "forbidden")
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16384)

	var input struct {
		Reason string `json:"reason"`
	}

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(&input); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request")
		return
	}

	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		response.Error(w, http.StatusBadRequest, "invalid request")
		return
	}

	reason := strings.TrimSpace(input.Reason)
	if reason == "" || utf8.RuneCountInString(reason) > 2000 {
		response.Error(w, http.StatusBadRequest, "invalid support reason")
		return
	}

	if h == nil || h.repo == nil {
		response.Error(
			w, http.StatusServiceUnavailable,
			"closure support unavailable",
		)
		return
	}

	state, err := h.repo.CompleteProtectedClosureByAdmin(
		r.Context(), userID, actor.UserID, reason,
	)

	if err != nil {
		switch {
		case errors.Is(err, ErrClosureSupportForbidden):
			response.Error(w, http.StatusForbidden, "forbidden")

		case errors.Is(err, ErrAccountNotFound):
			response.Error(w, http.StatusNotFound, "account not found")

		case errors.Is(err, ErrInvalidState),
			errors.Is(err, ErrOutstandingObligations):
			response.Error(
				w, http.StatusConflict,
				"account closure requirements outstanding",
			)

		default:
			response.Error(
				w, http.StatusInternalServerError,
				"account closure completion failed",
			)
		}
		return
	}

	response.JSON(w, http.StatusOK, struct {
		AccountStatus State `json:"account_status"`
	}{
		AccountStatus: state,
	})
}

func RegisterSupportRoutes(
	r chi.Router,
	handler *SupportHandler,
	authMiddleware func(http.Handler) http.Handler,
	adminMiddleware func(http.Handler) http.Handler,
) {
	r.With(authMiddleware, adminMiddleware).Post(
		"/admin/users/{userID}/closure/complete",
		handler.CompleteClosure,
	)
}
