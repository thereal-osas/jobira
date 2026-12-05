package profilemedia

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
)

type FinalizedMediaRepository interface {
	RegisterFinalizedMedia(ctz context.Context, media *ProfileMedia) (*ProfileMedia, bool, error)
}

func (r *SQLRepository) RegisterFinalizedMedia(ctx context.Context, media *ProfileMedia) (*ProfileMedia, bool, error) {
	if media == nil || strings.TrimSpace(media.SourceUploadKey) == "" ||
		strings.TrimSpace(media.StorageKey) == "" ||
		!isKnownMediaType(media.MediaType) {
		return nil, false, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, false, err
	}
	defer tx.Rollback()

	var ownerType string
	var ownerID uint

	switch {
	case media.OwnerUserID != nil && media.CompanyID == nil:
		ownerType = "users"
		ownerID = *media.OwnerUserID
		if !isValidUserMediaType(media.MediaType) {
			return nil, false, ErrInvalidMediaType
		}

	case media.CompanyID != nil && media.OwnerUserID == nil:
		ownerType = "companies"
		ownerID = *media.CompanyID
		if !isValidCompanyMediaType(media.MediaType) {
			return nil, false, ErrInvalidMediaType
		}

	default:
		return nil, false, ErrInvalidInput
	}

	// Serialize finalisation requests for this owners.
	// PostgresSQL transcation=scoped advisory locks are released
	// automatically when the transcation ends.
	_, err = tx.ExecContext(
		ctx,
		`SELECT pg_advisory_xact_lock(hashtext($1), hashtext($2))`,
		ownerType,
		fmt.Sprint(ownerID),
	)
	if err != nil {
		return nil, false, err
	}

	// Check duplicate identity inside the owner lock.
	var existingID uint

	err = tx.QueryRowContext(
		ctx,
		`
		SELECT id
		FROM profile_media
		WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND source_upload_key = $1`,
		media.SourceUploadKey,
	).Scan(&existingID)

	if err == nil {
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}

		existing, err := r.GetBySourceUploadKey(
			ctx,
			media.SourceUploadKey,
		)
		if err != nil {
			return nil, false, err
		}

		if existing.MediaType != media.MediaType {
			return nil, false, ErrInvalidInput
		}

		if ownerType == "users" {
			if existing.OwnerUserID == nil ||
				*existing.OwnerUserID != ownerID {
				return nil, false, Errforbidden
			}
		} else {
			if existing.CompanyID == nil ||
				*existing.CompanyID != ownerID {
				return nil, false, Errforbidden
			}
		}

		return existing, false, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, false, err
	}

	var count int
	switch ownerType {
	case "users":
		err = tx.QueryRowContext(
			ctx,
			`
			SELECT COUNT(*)
			FROM profile_media
			WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND owner_user_id = $1
				AND media_type = $2`,
			ownerID,
			media.MediaType,
		).Scan(&count)

	case "companies":
		err = tx.QueryRowContext(
			ctx,
			`SELECT COUNT(*)
			FROM profile_media
			WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND company_id = $1
				AND media_type = $2`,
			ownerID,
			media.MediaType,
		).Scan(&count)
	}

	if err != nil {
		return nil, false, err
	}

	if err := validateMediaLimit(media.MediaType, count); err != nil {
		return nil, false, err
	}

	err = tx.QueryRowContext(
		ctx,
		`
		INSERT INTO profile_media (
			owner_user_id,
			company_id,
			media_type,
			url,
			storage_key,
			source_upload_key,
			caption,
			sort_order
		)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		RETURNING id, created_at, updated_at`,
		media.OwnerUserID,
		media.CompanyID,
		media.MediaType,
		media.URL,
		media.StorageKey,
		media.SourceUploadKey,
		media.Caption,
		media.SortOrder,
	).Scan(
		&media.ID,
		&media.CreatedAt,
		&media.UpdatedAt,
	)

	if err != nil {
		return nil, false, err
	}

	if err := tx.Commit(); err != nil {
		return nil, false, err
	}

	return media, true, nil
}

var _ FinalizedMediaRepository = (*SQLRepository)(nil)
