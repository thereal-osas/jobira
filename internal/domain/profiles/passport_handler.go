package profiles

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

type PassportHandler struct {
	repo               *PassportRepository
	portfolioIssuer    PassportUploadIssuer
	portfolioFinalizer *PassportPortfolioFinalizer
	portfolioSigner    PassportPortfolioDownloadSigner
}

func NewPassportHandler(repo *PassportRepository) *PassportHandler {
	return &PassportHandler{repo: repo}
}

func passportError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrPassportEvidenceConflict),
		errors.Is(err, ErrPassportMediaDuplicate),
		errors.Is(err, ErrPassportMediaLimit):
		response.Error(w, http.StatusConflict, "passport operation conflicts with existing evidence or allowance")
	case errors.Is(err, ErrPassportMediaOwnership):
		response.Error(w, http.StatusForbidden, "media access denied")
	case errors.Is(err, ErrPassportPortfolioInvalid),
		errors.Is(err, ErrPassportMediaMetadata):
		response.Error(w, http.StatusBadRequest, "invalid portfolio evidence")
	case errors.Is(err, ErrEarningsSubscriptionRequired):
		response.Error(w, http.StatusForbidden, "earnings intelligence requires Standard or Premium access")
	case errors.Is(err, ErrPassportInvalid):
		response.Error(w, http.StatusBadRequest, err.Error())
	case errors.Is(err, ErrPassportForbidden):
		response.Error(w, http.StatusForbidden, err.Error())
	case errors.Is(err, ErrPassportNotFound):
		response.Error(w, http.StatusNotFound, err.Error())
	default:
		response.Error(w, http.StatusInternalServerError, "passport operation failed")
	}
}

func passportID(r *http.Request, name string) (uint, error) {
	id, err := strconv.ParseUint(chi.URLParam(r, name), 10, 64)
	if err != nil || id == 0 {
		return 0, ErrPassportInvalid
	}
	return uint(id), nil
}

func (h *PassportHandler) List(w http.ResponseWriter, r *http.Request) {
	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	ownerID := user.UserID

	if chi.URLParam(r, "userID") != "" {
		ownerID, err = passportID(r, "userID")
		if err != nil {
			passportError(w, err)
			return
		}
	}

	entries, err := h.repo.List(r.Context(), user.UserID, ownerID)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, entries)
}

func (h *PassportHandler) Save(w http.ResponseWriter, r *http.Request) {
	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	var entryID uint

	if r.Method == http.MethodPut {
		entryID, err = passportID(r, "entryID")
		if err != nil {
			passportError(w, err)
			return
		}
	}

	r.Body = http.MaxBytesReader(w, r.Body, 16384)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	var req PassportEntryRequest

	if err := decoder.Decode(&req); err != nil {
		passportError(w, ErrPassportInvalid)
		return
	}

	if err := decoder.Decode(new(any)); err != io.EOF {
		passportError(w, ErrPassportInvalid)
		return
	}

	entry, err := h.repo.Save(r.Context(), user.UserID, entryID, req)
	if err != nil {
		passportError(w, err)
		return
	}

	status := http.StatusOK

	if entryID == 0 {
		status = http.StatusCreated
	}

	response.JSON(w, status, entry)
}

func (h *PassportHandler) Delete(w http.ResponseWriter, r *http.Request) {
	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	entryID, err := passportID(r, "entryID")
	if err != nil {
		passportError(w, err)
		return
	}

	if err := h.repo.Delete(r.Context(), user.UserID, entryID); err != nil {
		passportError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *PassportHandler) SoloEarnings(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	if err := h.repo.AuthorizeEarningsIntelligence(
		r.Context(), user.UserID,
	); err != nil {
		passportError(w, err)
		return
	}

	result, err := h.repo.GetSoloEarningsIntelligence(
		r.Context(), user.UserID,
	)
	if err != nil {
		passportError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}
func RegisterPassportRoutes(
	r chi.Router,
	h *PassportHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/professional-passport", func(r chi.Router) {
		r.Use(authMiddleware)

		r.Get("/me", h.List)
		r.Get("/me/earnings", h.SoloEarnings)
		r.Post("/me/experience", h.SubmitExperience)
		r.Post("/me/references", h.SubmitReference)
		r.Get("/me/historical-rewards", h.HistoricalRewards)
		r.Get("/me/evidence", h.EvidenceOverview)
		r.Post("/me/portfolio/projects", h.CreatePortfolioProject)
		r.Post("/me/portfolio/projects/{projectID}/upload-ticket", h.PortfolioUploadTicket)
		r.Post("/me/portfolio/projects/{projectID}/finalize", h.FinalizePortfolioMedia)
		r.Get("/portfolio/media/{mediaID}/download", h.PortfolioDownload)
		r.Post("/me/entries", h.Save)
		r.Put("/me/entries/{entryID}", h.Save)
		r.Delete("/me/entries/{entryID}", h.Delete)
		r.Get("/users/{userID}", h.List)
	})
}
