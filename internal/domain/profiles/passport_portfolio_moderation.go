package profiles

import (
	"context"
	"database/sql"
	"errors"
)

func (r *PassportRepository) ReviewPortfolioProject(
	ctx context.Context,
	reviewerID, projectID uint,
	req PassportPortfolioReviewRequest,
) error {
	if reviewerID == 0 {
		return ErrPassportForbidden
	}

	if projectID == 0 {
		return ErrPassportPortfolioInvalid
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := authorizePassportReviewer(
		ctx, tx, reviewerID,
	); err != nil {
		return err
	}

	var ownerID uint
	var classification, currentStatus string

	err = tx.QueryRowContext(ctx, `
        SELECT user_id, classification, status
        FROM passport_portfolio_projects
        WHERE id = $1
        FOR UPDATE
    `, projectID).Scan(
		&ownerID,
		&classification,
		&currentStatus,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPassportNotFound
	}

	if err != nil {
		return err
	}

	if reviewerID == ownerID {
		return ErrPassportForbidden
	}

	if err := req.Validate(
		classification, currentStatus,
	); err != nil {
		return err
	}

	if req.Status == "verified" ||
		req.Status == "promotional_only" {

		if err := r.authorizeOwner(
			ctx, tx, ownerID,
		); err != nil {
			return err
		}

		rows, err := tx.QueryContext(ctx, `
            SELECT
                pm.moderation_status,
                m.metadata_verified_at IS NOT NULL,
                COALESCE(pm.storage_key, '')
            FROM passport_portfolio_media m
            JOIN profile_media pm
              ON pm.id = m.media_id
            WHERE m.project_id = $1
            ORDER BY pm.id
            FOR UPDATE OF pm
        `, projectID)

		if err != nil {
			return err
		}

		mediaCount := 0

		for rows.Next() {
			var mediaStatus string
			var metadataVerified bool
			var storageKey string

			if err := rows.Scan(
				&mediaStatus,
				&metadataVerified,
				&storageKey,
			); err != nil {
				rows.Close()
				return err
			}

			if mediaStatus != "approved" ||
				!metadataVerified ||
				storageKey == "" {
				rows.Close()
				return ErrPassportPortfolioInvalid
			}

			mediaCount++
		}

		if err := rows.Err(); err != nil {
			rows.Close()
			return err
		}

		rows.Close()

		if mediaCount == 0 {
			return ErrPassportPortfolioInvalid
		}
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE passport_portfolio_projects
        SET status = $2,
            reviewed_by = $3,
            reviewed_at = NOW(),
            review_reason = $4,
            updated_at = NOW()
        WHERE id = $1
          AND status = $5
    `,
		projectID,
		req.Status,
		reviewerID,
		req.Reason,
		currentStatus,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()

	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrPassportPortfolioInvalid
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO passport_portfolio_review_events (
            project_id,
            reviewer_id,
            previous_status,
            new_status,
            reason
        )
        VALUES ($1,$2,$3,$4,$5)
    `,
		projectID,
		reviewerID,
		currentStatus,
		req.Status,
		req.Reason,
	)

	if err != nil {
		return err
	}

	if _, err := reconcilePassportHistoricalXPTx(
		ctx, tx, ownerID, "Professional portfolio review: "+req.Status,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func passportVerifiedPortfolioCount(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) (int, error) {
	var count int

	err := tx.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM passport_portfolio_projects p
        WHERE p.user_id = $1
          AND p.classification = 'professional_work'
          AND p.status = 'verified'
          AND EXISTS (
              SELECT 1
              FROM passport_portfolio_media m
              JOIN profile_media pm
                ON pm.id = m.media_id
              WHERE m.project_id = p.id
                AND m.metadata_verified_at IS NOT NULL
                AND pm.moderation_status = 'approved'
                AND COALESCE(pm.storage_key, '') <> ''
          )
          AND NOT EXISTS (
              SELECT 1
              FROM passport_portfolio_media m
              JOIN profile_media pm
                ON pm.id = m.media_id
              WHERE m.project_id = p.id
                AND (
                    m.metadata_verified_at IS NULL
                    OR pm.moderation_status <> 'approved'
                    OR COALESCE(pm.storage_key, '') = ''
                )
          )
    `, ownerID).Scan(&count)

	return count, err
}
