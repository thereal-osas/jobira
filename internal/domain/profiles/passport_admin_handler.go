package profiles

import (
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func (h *PassportHandler) ReviewProfessionalEvidence(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	evidenceID, err := passportID(r, "evidenceID")
	if err != nil {
		passportError(w, err)
		return
	}

	kind := chi.URLParam(r, "kind")

	if kind != "experience" && kind != "reference" {
		passportError(w, ErrPassportInvalid)
		return
	}

	var req PassportEvidenceReview

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	err = h.repo.ReviewEvidence(
		r.Context(),
		user.UserID,
		evidenceID,
		kind,
		req,
	)

	if err != nil {
		passportError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func (h *PassportHandler) ReviewProfessionalPortfolio(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	projectID, err := passportID(r, "projectID")
	if err != nil {
		passportError(w, err)
		return
	}

	var req PassportPortfolioReviewRequest

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	err = h.repo.ReviewPortfolioProject(
		r.Context(),
		user.UserID,
		projectID,
		req,
	)

	if err != nil {
		passportError(w, err)
		return
	}

	w.WriteHeader(http.StatusNoContent)
}

func RegisterPassportAdminRoutes(
	r chi.Router,
	h *PassportHandler,
	authMiddleware func(http.Handler) http.Handler,
	adminOnlyMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/admin/professional-passport", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Use(adminOnlyMiddleware)
		r.Get("/pending-reviews", h.PendingReviews)

		r.Post(
			"/evidence/{kind}/{evidenceID}/review",
			h.ReviewProfessionalEvidence,
		)

		r.Post(
			"/portfolio/projects/{projectID}/review",
			h.ReviewProfessionalPortfolio,
		)
	})
}
