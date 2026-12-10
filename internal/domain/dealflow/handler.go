package dealflow

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type Repository interface {
	OpenConversation(
		context.Context, uint, uint,
	) (*ConversationLink, error)

	GetHistory(
		context.Context, uint, uint,
	) (*History, error)

	SubmitOffer(
		context.Context, uint, uint, OfferRequest,
	) (*Negotiation, *Offer, error)

	Decide(
		context.Context, uint, uint, DecisionRequest,
	) (*Negotiation, error)
}

type Handler struct {
	repo Repository
}

func NewHandler(repo Repository) *Handler {
	return &Handler{repo: repo}
}

func writeError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidOffer),
		errors.Is(err, ErrMinimumRate):
		response.Error(w, http.StatusBadRequest, err.Error())

	case errors.Is(err, ErrForbidden):
		response.Error(w, http.StatusForbidden, err.Error())

	case errors.Is(err, ErrNotFound):
		response.Error(w, http.StatusNotFound, err.Error())

	case errors.Is(err, ErrAttemptLimit),
		errors.Is(err, ErrWrongTurn),
		errors.Is(err, ErrNegotiationClosed),
		errors.Is(err, ErrStaleAttempt),
		errors.Is(err, ErrNoOffer),
		errors.Is(err, ErrApplicationUnavailable):
		response.Error(w, http.StatusConflict, err.Error())

	default:
		response.Error(
			w,
			http.StatusInternalServerError,
			"internal server error",
		)
	}
}

func requestIDs(
	w http.ResponseWriter,
	r *http.Request,
) (uint, uint, bool) {
	user, err := identity.FromContext(r.Context())

	if err != nil || user.UserID == 0 {
		response.Error(
			w, http.StatusUnauthorized, "unauthorized",
		)
		return 0, 0, false
	}

	id, err := strconv.ParseUint(
		chi.URLParam(r, "applicationID"), 10, 64,
	)

	if err != nil || id == 0 {
		response.Error(
			w,
			http.StatusBadRequest,
			"invalid application id",
		)
		return 0, 0, false
	}

	return uint(id), user.UserID, true
}

func decodeBody(
	w http.ResponseWriter,
	r *http.Request,
	dst interface{},
) error {
	if r.Body == nil {
		return ErrInvalidOffer
	}

	r.Body = http.MaxBytesReader(w, r.Body, 32768)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		return ErrInvalidOffer
	}

	var extra interface{}

	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		return ErrInvalidOffer
	}

	return nil
}

func (h *Handler) GetHistory(
	w http.ResponseWriter,
	r *http.Request,
) {
	applicationID, actorID, ok := requestIDs(w, r)

	if !ok {
		return
	}

	result, err := h.repo.GetHistory(
		r.Context(), applicationID, actorID,
	)

	if err != nil {
		writeError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) SubmitOffer(
	w http.ResponseWriter,
	r *http.Request,
) {
	applicationID, actorID, ok := requestIDs(w, r)

	if !ok {
		return
	}

	var req OfferRequest

	if err := decodeBody(w, r, &req); err != nil {
		writeError(w, err)
		return
	}

	negotiation, offer, err := h.repo.SubmitOffer(
		r.Context(), applicationID, actorID, req,
	)

	if err != nil {
		writeError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, struct {
		Negotiation *Negotiation `json:"negotiation"`
		Offer       *Offer       `json:"offer"`
	}{
		Negotiation: negotiation,
		Offer:       offer,
	})
}

func (h *Handler) Decide(
	w http.ResponseWriter,
	r *http.Request,
) {
	applicationID, actorID, ok := requestIDs(w, r)

	if !ok {
		return
	}

	var body struct {
		ExpectedAttempt *int  `json:"expected_attempt"`
		Accept          *bool `json:"accept"`
	}

	if err := decodeBody(w, r, &body); err != nil {
		writeError(w, err)
		return
	}

	if body.Accept == nil ||
		body.ExpectedAttempt == nil ||
		*body.ExpectedAttempt < 1 ||
		*body.ExpectedAttempt > MaxAttempts {
		writeError(w, ErrInvalidOffer)
		return
	}

	result, err := h.repo.Decide(
		r.Context(),
		applicationID,
		actorID,
		DecisionRequest{
			ExpectedAttempt: *body.ExpectedAttempt,
			Accept:          *body.Accept,
		},
	)

	if err != nil {
		writeError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func (h *Handler) OpenConversation(
	w http.ResponseWriter,
	r *http.Request,
) {
	applicationID, actorID, ok := requestIDs(w, r)

	if !ok {
		return
	}

	result, err := h.repo.OpenConversation(
		r.Context(), applicationID, actorID,
	)

	if err != nil {
		writeError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}

func RegisterRoutes(
	router chi.Router,
	handler *Handler,
	authMiddleware func(http.Handler) http.Handler,
) {
	router.Route("/dealflow", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Post(
			"/applications/{applicationID}/conversation",
			handler.OpenConversation,
		)

		r.Get(
			"/applications/{applicationID}",
			handler.GetHistory,
		)

		r.Post(
			"/applications/{applicationID}/offers",
			handler.SubmitOffer,
		)

		r.Post(
			"/applications/{applicationID}/decision",
			handler.Decide,
		)
	})
}
