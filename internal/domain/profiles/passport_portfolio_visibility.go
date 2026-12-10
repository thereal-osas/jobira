package profiles

import (
	"context"
	"database/sql"
	"errors"
)

type PassportPortfolioDownloadSigner interface {
	CreatePortfolioDownloadURL(
		context.Context,
		string,
		uint,
		string,
	) (string, error)
}

type PassportPortfolioDownload struct {
	MediaID         uint   `json:"media_id"`
	ProjectID       uint   `json:"project_id"`
	Classification  string `json:"classification"`
	Status          string `json:"status"`
	Format          string `json:"format"`
	AIUsage         string `json:"ai_usage"`
	DurationSeconds int    `json:"duration_seconds"`
	AIGenerated     bool   `json:"ai_generated"`
	DownloadURL     string `json:"download_url"`
}

func (r *PassportRepository) GetPortfolioDownload(
	ctx context.Context,
	viewerID, mediaID uint,
	signer PassportPortfolioDownloadSigner,
) (PassportPortfolioDownload, error) {
	var result PassportPortfolioDownload

	if viewerID == 0 || mediaID == 0 {
		return result, ErrPassportForbidden
	}

	if signer == nil {
		return result, errors.New(
			"portfolio download storage unavailable",
		)
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		ReadOnly:  true,
		Isolation: sql.LevelRepeatableRead,
	})

	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	var ownerID uint
	var storageKey string

	err = tx.QueryRowContext(ctx, `
        SELECT
            pm.id,
            p.id,
            p.user_id,
            p.classification,
            p.status,
            m.format,
            m.ai_usage,
            m.duration_seconds,
            COALESCE(pm.storage_key, '')
        FROM passport_portfolio_media m
        JOIN passport_portfolio_projects p
          ON p.id = m.project_id
        JOIN profile_media pm
          ON pm.id = m.media_id
        JOIN users owner
          ON owner.id = p.user_id
        JOIN users viewer
          ON viewer.id = $1
        WHERE pm.id = $2
          AND viewer.account_status = 'active'
          AND pm.owner_user_id = p.user_id
          AND m.metadata_verified_at IS NOT NULL
          AND (
              viewer.role = 'admin'
              OR (
                  p.user_id = viewer.id
                  AND owner.account_status = 'active'
              )
              OR (
                  owner.account_status = 'active'
                  AND pm.moderation_status = 'approved'
                  AND (
                      (
                          p.classification = 'professional_work'
                          AND p.status = 'verified'
                      )
                      OR (
                          p.classification = 'ai_promotion'
                          AND p.status = 'promotional_only'
                      )
                  )
                  AND NOT EXISTS (
                      SELECT 1
                      FROM passport_portfolio_media other
                      JOIN profile_media other_pm
                        ON other_pm.id = other.media_id
                      WHERE other.project_id = p.id
                        AND (
                            other.metadata_verified_at IS NULL
                            OR other_pm.moderation_status <> 'approved'
                            OR COALESCE(
                                other_pm.storage_key, ''
                            ) = ''
                        )
                  )
              )
          )
    `, viewerID, mediaID).Scan(
		&result.MediaID,
		&result.ProjectID,
		&ownerID,
		&result.Classification,
		&result.Status,
		&result.Format,
		&result.AIUsage,
		&result.DurationSeconds,
		&storageKey,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return PassportPortfolioDownload{},
			ErrPassportNotFound
	}

	if err != nil {
		return PassportPortfolioDownload{}, err
	}

	if storageKey == "" {
		return PassportPortfolioDownload{},
			ErrPassportMediaMetadata
	}

	result.AIGenerated =
		result.Classification == "ai_promotion"

	result.DownloadURL, err =
		signer.CreatePortfolioDownloadURL(
			ctx,
			"users",
			ownerID,
			storageKey,
		)

	if err != nil {
		return PassportPortfolioDownload{}, err
	}

	if err := tx.Commit(); err != nil {
		return PassportPortfolioDownload{}, err
	}

	return result, nil
}
