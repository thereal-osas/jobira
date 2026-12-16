package favorites

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type TalentPoolHandler struct {
	repo *TalentPoolRepository
}

func NewTalentPoolHandler(repo *TalentPoolRepository) *TalentPoolHandler {
	return &TalentPoolHandler{repo: repo}
}

func talentHTTPError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrInvalidInput):
		response.Error(w, http.StatusBadRequest, "invalid input")
	case errors.Is(err, ErrTalentForbidden),
		errors.Is(err, ErrCleanerBlocked):
		response.Error(w, http.StatusForbidden, "talent pool access denied")
	case errors.Is(err, ErrCleanerTalentSubscription):
		response.Error(w, http.StatusForbidden, "cleaner subscription required to accept talent pool invitation")
	case errors.Is(err, ErrTalentSubscription):
		response.Error(w, http.StatusForbidden, "eligible talent pool subscription required")
	case errors.Is(err, ErrTalentCapacity):
		response.Error(w, http.StatusConflict, "talent pool capacity reached")
	case errors.Is(err, ErrTalentNotFound):
		response.Error(w, http.StatusNotFound, "invitation not found")
	case errors.Is(err, ErrTalentConflict):
		response.Error(w, http.StatusConflict, "invalid membership transition or existing invitation")
	default:
		response.Error(w, http.StatusInternalServerError, "talent pool operation failed")
	}
}

func talentDecode(w http.ResponseWriter, r *http.Request, dst interface{}) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 8192)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(dst); err != nil {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return false
	}

	if err := decoder.Decode(new(interface{})); err != io.EOF {
		response.Error(w, http.StatusBadRequest, "invalid request body")
		return false
	}

	return true
}

func (h *TalentPoolHandler) Invite(w http.ResponseWriter, r *http.Request) {
	actor, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := parseIDParam(r, "companyID")
	if err != nil || companyID == 0 {
		talentHTTPError(w, ErrInvalidInput)
		return
	}

	var req struct {
		CleanerID uint   `json:"cleaner_id"`
		Message   string `json:"message"`
	}

	if !talentDecode(w, r, &req) {
		return
	}

	entry, err := h.repo.Invite(
		r.Context(), actor.UserID, companyID,
		req.CleanerID, req.Message,
	)

	if err != nil {
		talentHTTPError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, entry)
}

func (h *TalentPoolHandler) InviteBulk(
	w http.ResponseWriter,
	r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := parseIDParam(r, "companyID")
	if err != nil || companyID == 0 {
		talentHTTPError(w, ErrInvalidInput)
		return
	}

	var req struct {
		CleanerIDs []uint `json:"cleaner_ids"`
		Message    string `json:"message"`
	}

	if !talentDecode(w, r, &req) {
		return
	}

	entries, err := h.repo.InviteBulk(
		r.Context(), actor.UserID, companyID,
		req.CleanerIDs, req.Message,
	)

	if err != nil {
		talentHTTPError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, entries)
}

func (h *TalentPoolHandler) Respond(w http.ResponseWriter, r *http.Request) {
	actor, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := parseIDParam(r, "entryID")
	if err != nil || id == 0 {
		talentHTTPError(w, ErrInvalidInput)
		return
	}

	var req struct {
		Accept *bool `json:"accept"`
	}

	if !talentDecode(w, r, &req) {
		return
	}

	if req.Accept == nil {
		talentHTTPError(w, ErrInvalidInput)
		return
	}

	entry, err := h.repo.Respond(
		r.Context(), actor.UserID, id, *req.Accept,
	)

	if err != nil {
		talentHTTPError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, entry)
}

func (h *TalentPoolHandler) end(
	w http.ResponseWriter, r *http.Request, leaving bool,
) {
	actor, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	id, err := parseIDParam(r, "entryID")
	if err != nil || id == 0 {
		talentHTTPError(w, ErrInvalidInput)
		return
	}

	entry, err := h.repo.End(
		r.Context(), actor.UserID, id, leaving,
	)

	if err != nil {
		talentHTTPError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, entry)
}

func (h *TalentPoolHandler) Remove(w http.ResponseWriter, r *http.Request) {
	h.end(w, r, false)
}

func (h *TalentPoolHandler) Leave(w http.ResponseWriter, r *http.Request) {
	h.end(w, r, true)
}

func (h *TalentPoolHandler) List(w http.ResponseWriter, r *http.Request) {
	actor, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var companyID uint

	if chi.URLParam(r, "companyID") != "" {
		companyID, err = parseIDParam(r, "companyID")

		if err != nil || companyID == 0 {
			talentHTTPError(w, ErrInvalidInput)
			return
		}
	}

	entries, err := h.repo.List(
		r.Context(), actor.UserID, companyID,
	)

	if err != nil {
		talentHTTPError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, http.StatusOK, entries)
}

func RegisterTalentPoolRoutes(
	r chi.Router,
	h *TalentPoolHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/talent-pool", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Get("/companies/{companyID}", h.List)
		r.Get("/companies/{companyID}/discovery", h.Discover)
		r.Post("/companies/{companyID}/invitations", h.Invite)
		r.Post("/companies/{companyID}/invitations/bulk", h.InviteBulk)
		r.Get("/me", h.List)
		r.Post("/entries/{entryID}/respond", h.Respond)
		r.Post("/entries/{entryID}/remove", h.Remove)
		r.Post("/entries/{entryID}/leave", h.Leave)
	})
}

func (h *TalentPoolHandler) Discover(
	w http.ResponseWriter,
	r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	companyID, err := parseIDParam(r, "companyID")
	if err != nil || companyID == 0 {
		talentHTTPError(w, ErrInvalidInput)
		return
	}

	candidates, err := h.repo.Discover(
		r.Context(),
		actor.UserID,
		companyID,
		r.URL.Query().Get("search"),
	)
	if err != nil {
		talentHTTPError(w, err)
		return
	}

	w.Header().Set("Cache-Control", "no-store")
	response.JSON(w, http.StatusOK, candidates)
}
