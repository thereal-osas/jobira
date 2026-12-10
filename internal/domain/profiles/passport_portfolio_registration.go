package profiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/platform/mediaupload"
)

func (r *PassportRepository) RegisterPromotedPortfolioMedia(
	ctx context.Context,
	ownerID, projectID uint,
	verified *mediaupload.VerifiedPortfolioObject,
	finalKey, aiUsage string,
) (uint, error) {
	if ownerID == 0 || projectID == 0 {
		return 0, ErrPassportForbidden
	}

	if verified == nil ||
		verified.VersionID == "" ||
		verified.VersionID == "null" ||
		!passportContentHashPattern.MatchString(
			verified.Metadata.ContentSHA256,
		) {
		return 0, ErrPassportMediaMetadata
	}

	prefix := fmt.Sprintf(
		"portfolio-media/users/%d/", ownerID,
	)

	sourcePrefix := fmt.Sprintf(
		"portfolio-pending/users/%d/", ownerID,
	)

	if !strings.HasPrefix(finalKey, prefix) ||
		!strings.HasPrefix(verified.ObjectKey, sourcePrefix) ||
		path.Clean(finalKey) != finalKey ||
		path.Clean(verified.ObjectKey) != verified.ObjectKey ||
		strings.Contains(finalKey, "\\") ||
		strings.Contains(verified.ObjectKey, "\\") ||
		strings.Count(finalKey, "/") != 3 ||
		strings.Count(verified.ObjectKey, "/") != 3 ||
		path.Ext(finalKey) != path.Ext(verified.ObjectKey) {
		return 0, ErrPassportMediaOwnership
	}

	switch path.Ext(finalKey) {
	case ".jpg", ".png", ".webp":
		if verified.Metadata.Format != "photo" {
			return 0, ErrPassportMediaMetadata
		}
	case ".mp4":
		if verified.Metadata.Format != "video" {
			return 0, ErrPassportMediaMetadata
		}
	default:
		return 0, ErrPassportMediaMetadata
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(
		ctx, tx, ownerID,
	); err != nil {
		return 0, err
	}

	if err := lockPassportPortfolioOwner(
		ctx, tx, ownerID,
	); err != nil {
		return 0, err
	}

	var classification, status string

	err = tx.QueryRowContext(ctx, `
        SELECT classification, status
        FROM passport_portfolio_projects
        WHERE id = $1 AND user_id = $2
        FOR UPDATE
    `, projectID, ownerID).Scan(
		&classification, &status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrPassportNotFound
	}

	if err != nil {
		return 0, err
	}

	if status != "pending" {
		return 0, ErrPassportPortfolioInvalid
	}

	req := PassportPortfolioMediaRequest{
		MediaID:         1,
		Format:          verified.Metadata.Format,
		DurationSeconds: verified.Metadata.DurationSeconds,
		AIUsage:         aiUsage,
	}

	if err := req.Validate(classification); err != nil {
		return 0, err
	}

	var duplicate bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM passport_portfolio_media m
            JOIN passport_portfolio_projects p
              ON p.id = m.project_id
            WHERE p.user_id = $1
              AND m.content_sha256 = $2
        )
        OR EXISTS (
            SELECT 1
            FROM profile_media
            WHERE storage_key = $3
               OR source_upload_key = $4
        )
    `,
		ownerID,
		verified.Metadata.ContentSHA256,
		finalKey,
		verified.ObjectKey,
	).Scan(&duplicate)

	if err != nil {
		return 0, err
	}

	if duplicate {
		return 0, ErrPassportMediaDuplicate
	}

	resolver := subscriptionaccess.PassportMediaAccessResolver{}

	tier, err := resolver.ResolvePassportMediaTier(
		ctx, tx, ownerID,
	)

	if err != nil {
		return 0, err
	}

	usage, err := passportPortfolioUsage(
		ctx, tx, ownerID,
	)

	if err != nil {
		return 0, err
	}

	requested := PassportMediaUsage{}

	if verified.Metadata.Format == "photo" {
		requested.Photos = 1
	} else {
		requested.Videos = 1
	}

	if err := ResolvePassportMediaAllowance(tier).
		CanAdd(usage, requested); err != nil {
		return 0, err
	}

	var mediaID uint

	err = tx.QueryRowContext(ctx, `
        INSERT INTO profile_media (
            owner_user_id,
            media_type,
            url,
            caption,
            sort_order,
            moderation_status,
            storage_key,
            source_upload_key,
            created_at,
            updated_at
        )
        VALUES (
            $1,
            'portfolio',
            '',
            '',
            0,
            'pending',
            $2,
            $3,
            NOW(),
            NOW()
        )
        RETURNING id
    `,
		ownerID,
		finalKey,
		verified.ObjectKey,
	).Scan(&mediaID)

	if err != nil {
		return 0, err
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO passport_portfolio_media (
            project_id,
            media_id,
            classification,
            format,
            duration_seconds,
            ai_usage,
            metadata_verified_at,
            content_sha256
        )
        VALUES ($1,$2,$3,$4,$5,$6,NOW(),$7)
    `,
		projectID,
		mediaID,
		classification,
		verified.Metadata.Format,
		verified.Metadata.DurationSeconds,
		aiUsage,
		verified.Metadata.ContentSHA256,
	)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return mediaID, nil
}
