package profiles

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"time"

	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type PassportUploadIssuer interface {
	CreatePortfolioUploadTicket(
		context.Context,
		mediaupload.UploadRequest,
	) (*mediaupload.UploadTicket, error)
}

func (h *PassportHandler) SetPortfolioStorage(
	issuer PassportUploadIssuer,
	finalizer *PassportPortfolioFinalizer,
	signer PassportPortfolioDownloadSigner,
) {
	h.portfolioIssuer = issuer
	h.portfolioFinalizer = finalizer
	h.portfolioSigner = signer
}

func (r *PassportRepository) authorizePendingPortfolio(
	ctx context.Context,
	ownerID, projectID uint,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, ownerID); err != nil {
		return err
	}

	var id uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM passport_portfolio_projects
        WHERE id = $1
          AND user_id = $2
          AND status = 'pending'
    `, projectID, ownerID).Scan(&id)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPassportNotFound
	}
	if err != nil {
		return err
	}

	return tx.Commit()
}

func passportStorageError(
	w http.ResponseWriter,
	err error,
) {
	switch {
	case errors.Is(err, mediaupload.ErrInvalidUpload),
		errors.Is(err, mediaupload.ErrInvalidPortfolioMedia):
		response.Error(
			w, http.StatusBadRequest,
			"invalid portfolio media",
		)
	case errors.Is(err, mediaupload.ErrVideoInspectionUnavailable),
		errors.Is(err, mediaupload.ErrVersionRequired):
		response.Error(
			w, http.StatusServiceUnavailable,
			"portfolio storage unavailable",
		)
	default:
		passportError(w, err)
	}
}

func (h *PassportHandler) PortfolioUploadTicket(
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

	var req struct {
		ContentType string `json:"content_type"`
		SizeBytes   int64  `json:"size_bytes"`
	}

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	if h.portfolioIssuer == nil {
		response.Error(
			w, http.StatusServiceUnavailable,
			"portfolio storage unavailable",
		)
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 15*time.Second,
	)
	defer cancel()

	if err := h.repo.authorizePendingPortfolio(
		ctx, user.UserID, projectID,
	); err != nil {
		passportError(w, err)
		return
	}

	ticket, err := h.portfolioIssuer.CreatePortfolioUploadTicket(
		ctx,
		mediaupload.UploadRequest{
			OwnerType:   "users",
			OwnerID:     user.UserID,
			ContentType: req.ContentType,
			SizeBytes:   req.SizeBytes,
		},
	)

	if err != nil {
		passportStorageError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, ticket)
}

func (h *PassportHandler) FinalizePortfolioMedia(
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

	var req struct {
		ObjectKey string `json:"object_key"`
		AIUsage   string `json:"ai_usage"`
	}

	if !passportDecodeRequest(w, r, &req) {
		return
	}

	if h.portfolioFinalizer == nil {
		response.Error(
			w, http.StatusServiceUnavailable,
			"portfolio storage unavailable",
		)
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 60*time.Second,
	)
	defer cancel()

	if err := h.repo.authorizePendingPortfolio(
		ctx, user.UserID, projectID,
	); err != nil {
		passportError(w, err)
		return
	}

	result, err := h.portfolioFinalizer.Finalize(
		ctx,
		user.UserID,
		projectID,
		req.ObjectKey,
		req.AIUsage,
	)

	if err != nil {
		passportStorageError(w, err)
		return
	}

	response.JSON(w, http.StatusCreated, result)
}

func (h *PassportHandler) PortfolioDownload(
	w http.ResponseWriter,
	r *http.Request,
) {
	w.Header().Set("Cache-Control", "no-store")

	user, err := identity.FromContext(r.Context())
	if err != nil {
		response.Error(w, http.StatusUnauthorized, "unauthorized")
		return
	}

	mediaID, err := passportID(r, "mediaID")
	if err != nil {
		passportError(w, err)
		return
	}

	if h.portfolioSigner == nil {
		response.Error(
			w, http.StatusServiceUnavailable,
			"portfolio storage unavailable",
		)
		return
	}

	ctx, cancel := context.WithTimeout(
		r.Context(), 15*time.Second,
	)
	defer cancel()

	result, err := h.repo.GetPortfolioDownload(
		ctx, user.UserID, mediaID, h.portfolioSigner,
	)

	if err != nil {
		passportStorageError(w, err)
		return
	}

	response.JSON(w, http.StatusOK, result)
}
