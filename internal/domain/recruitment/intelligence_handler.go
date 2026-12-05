package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

var ErrRecruitmentIntelligenceSubscriptionRequired = errors.New("recruitment intelligence requires Standard or Premium")

func recruitmentIntelligenceTierAllowed(tier string) bool {
	return tier == "standard" || tier == "premium"
}

func (r *SQLRepository) AuthorizeRecruitmentIntelligence(
	ctx context.Context,
	companyID, requesterID uint,
) error {
	if companyID == 0 || requesterID == 0 {
		return ErrInvalidOutcome
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var ownerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT c.owner_id
        FROM companies c
        JOIN users owner ON owner.id = c.owner_id
        WHERE c.id = $1
          AND c.owner_id = $2
          AND c.account_type = 'recruiter'
          AND owner.role = 'recruiter'
          AND owner.account_family = 'recruiter'
          AND owner.account_status = 'active'
        FOR SHARE OF c, owner
    `, companyID, requesterID).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrHiringForbidden
	}

	if err != nil {
		return err
	}

	tier, err := subscriptionaccess.ResolveAccountSubscriptionTier(
		ctx, tx, ownerID,
	)

	if err != nil {
		return err
	}

	if !recruitmentIntelligenceTierAllowed(tier) {
		return ErrRecruitmentIntelligenceSubscriptionRequired
	}

	return tx.Commit()
}

type RecruitmentIntelligenceReader interface {
	AuthorizeRecruitmentIntelligence(
		context.Context, uint, uint,
	) error

	GetRecruitmentIntelligence(
		context.Context, uint, uint,
	) (RecruitmentIntelligence, error)

	GetRecruitmentPerformance(
		context.Context, uint, uint,
	) (RecruitmentPerformance, error)
}

type IntelligenceHandler struct {
	repo RecruitmentIntelligenceReader
}

func NewIntelligenceHandler(
	repo RecruitmentIntelligenceReader,
) *IntelligenceHandler {
	return &IntelligenceHandler{repo: repo}
}

func recruitmentIntelligenceError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, ErrInvalidOutcome):
		response.Error(w, 400, "invalid recruitment request")

	case errors.Is(err, ErrHiringForbidden):
		response.Error(w, 403, "recruitment access denied")

	case errors.Is(err, ErrRecruitmentIntelligenceSubscriptionRequired):
		response.Error(w, 403, "Standard or Premium subscription required")

	default:
		response.Error(w, 500, "recruitment intelligence unavailable")
	}
}

func (h *IntelligenceHandler) serve(
	w http.ResponseWriter,
	r *http.Request,
	performance bool,
) {
	w.Header().Set("Cache-Control", "no-store")

	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	id, err := strconv.ParseUint(
		chi.URLParam(r, "companyID"), 10, 32,
	)

	if err != nil || id == 0 {
		recruitmentIntelligenceError(w, ErrInvalidOutcome)
		return
	}

	if h == nil || h.repo == nil {
		response.Error(w, 503, "recruitment intelligence unavailable")
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 10*time.Second,
	)
	defer cancel()

	companyID := uint(id)

	if err := h.repo.AuthorizeRecruitmentIntelligence(
		ctx, companyID, actor.UserID,
	); err != nil {
		recruitmentIntelligenceError(w, err)
		return
	}

	if performance {
		result, err := h.repo.GetRecruitmentPerformance(
			ctx, companyID, actor.UserID,
		)

		if err != nil {
			recruitmentIntelligenceError(w, err)
			return
		}

		response.JSON(w, 200, result)
		return
	}

	result, err := h.repo.GetRecruitmentIntelligence(
		ctx, companyID, actor.UserID,
	)

	if err != nil {
		recruitmentIntelligenceError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func (h *IntelligenceHandler) Dashboard(
	w http.ResponseWriter,
	r *http.Request,
) {
	h.serve(w, r, false)
}

func (h *IntelligenceHandler) Performance(
	w http.ResponseWriter,
	r *http.Request,
) {
	h.serve(w, r, true)
}

func RegisterIntelligenceRoutes(
	r chi.Router,
	handler *IntelligenceHandler,
	authMiddleware func(http.Handler) http.Handler,
) {
	r.Route("/recruitment-intelligence/{companyID}", func(r chi.Router) {
		r.Use(authMiddleware)
		r.Get("/dashboard", handler.Dashboard)
		r.Get("/performance", handler.Performance)
	})
}
