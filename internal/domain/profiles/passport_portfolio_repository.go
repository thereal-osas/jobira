package profiles

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
)

var (
	ErrPassportMediaOwnership = errors.New(
		"portfolio media ownership could not be established",
	)
	ErrPassportMediaDuplicate = errors.New(
		"portfolio media has already been used",
	)
	ErrPassportMediaMetadata = errors.New(
		"verified media metadata is required",
	)
)

var passportContentHashPattern = regexp.MustCompile(
	`^[0-9a-f]{64}$`,
)

// Internal storage integration contract.
// Values must originate from server-side file inspection,
// never directly from an HTTP request.
type PassportVerifiedMedia struct {
	MediaID         uint
	Format          string
	DurationSeconds int
	ContentSHA256   string
	StorageKey      string
}

// Resolves effective subscription access inside the
// same transaction used to enforce media capacity.
type PassportMediaTierResolver interface {
	ResolvePassportMediaTier(
		context.Context,
		*sql.Tx,
		uint,
	) (string, error)
}

func (r *PassportRepository) CreatePortfolioProject(
	ctx context.Context,
	ownerID uint,
	req PassportPortfolioProjectRequest,
) (uint, error) {
	if ownerID == 0 {
		return 0, ErrPassportForbidden
	}

	if err := req.Validate(); err != nil {
		return 0, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, ownerID); err != nil {
		return 0, err
	}

	var projectID uint

	err = tx.QueryRowContext(ctx, `
        INSERT INTO passport_portfolio_projects (
            user_id,
            title,
            description,
            evidence_summary,
            permission_confirmed,
            classification
        )
        VALUES ($1,$2,$3,$4,$5,$6)
        RETURNING id
    `,
		ownerID,
		req.Title,
		req.Description,
		req.EvidenceSummary,
		req.PermissionConfirmed,
		req.Classification,
	).Scan(&projectID)

	if err != nil {
		return 0, err
	}

	if err := tx.Commit(); err != nil {
		return 0, err
	}

	return projectID, nil
}

func lockPassportPortfolioOwner(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) error {
	_, err := tx.ExecContext(ctx, `
        SELECT pg_advisory_xact_lock(
            hashtextextended(
                'jobira:passport-portfolio:' || $1::text,
                0
            )
        )
    `, ownerID)

	return err
}

func passportPortfolioUsage(
	ctx context.Context,
	tx *sql.Tx,
	ownerID uint,
) (PassportMediaUsage, error) {
	var usage PassportMediaUsage

	err := tx.QueryRowContext(ctx, `
        SELECT
            COUNT(*) FILTER (WHERE m.format = 'photo'),
            COUNT(*) FILTER (WHERE m.format = 'video')
        FROM passport_portfolio_media m
        JOIN passport_portfolio_projects p
          ON p.id = m.project_id
        WHERE p.user_id = $1
    `, ownerID).Scan(&usage.Photos, &usage.Videos)

	return usage, err
}

func (r *PassportRepository) AttachVerifiedPortfolioMedia(
	ctx context.Context,
	ownerID, projectID uint,
	metadata PassportVerifiedMedia,
	aiUsage string,
	resolver PassportMediaTierResolver,
) error {
	if ownerID == 0 {
		return ErrPassportForbidden
	}

	if projectID == 0 ||
		metadata.MediaID == 0 ||
		metadata.StorageKey == "" ||
		!passportContentHashPattern.MatchString(
			metadata.ContentSHA256,
		) ||
		resolver == nil {
		return ErrPassportMediaMetadata
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, ownerID); err != nil {
		return err
	}

	if err := lockPassportPortfolioOwner(
		ctx, tx, ownerID,
	); err != nil {
		return err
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
		return ErrPassportNotFound
	}

	if err != nil {
		return err
	}

	if status != "pending" {
		return ErrPassportPortfolioInvalid
	}

	req := PassportPortfolioMediaRequest{
		MediaID:         metadata.MediaID,
		Format:          metadata.Format,
		DurationSeconds: metadata.DurationSeconds,
		AIUsage:         aiUsage,
	}

	if err := req.Validate(classification); err != nil {
		return err
	}

	var mediaOwner uint
	var storageKey string
	var companyID sql.NullInt64

	err = tx.QueryRowContext(ctx, `
        SELECT
            COALESCE(owner_user_id, 0),
            COALESCE(storage_key, ''),
            company_id
        FROM profile_media
        WHERE id = $1
          AND media_type = 'portfolio'
          AND moderation_status IN ('pending','approved')
        FOR UPDATE
    `, metadata.MediaID).Scan(
		&mediaOwner, &storageKey, &companyID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPassportMediaOwnership
	}

	if err != nil {
		return err
	}

	if storageKey != metadata.StorageKey {
		return ErrPassportMediaMetadata
	}

	if companyID.Valid {
		var companyOwned bool

		err = tx.QueryRowContext(ctx, `
            SELECT EXISTS (
                SELECT 1
                FROM companies c
                JOIN company_members cm
                  ON cm.company_id = c.id
                WHERE c.id = $1
                  AND cm.user_id = $2
                  AND cm.role = 'owner'
                  AND cm.status = 'active'
            )
        `, companyID.Int64, ownerID).Scan(&companyOwned)

		if err != nil {
			return err
		}

		if !companyOwned {
			return ErrPassportMediaOwnership
		}
	} else if mediaOwner != ownerID {
		return ErrPassportMediaOwnership
	}

	var duplicate bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM passport_portfolio_media m
            JOIN passport_portfolio_projects p
              ON p.id = m.project_id
            WHERE m.media_id = $1
               OR (
                   p.user_id = $2
                   AND m.content_sha256 = $3
               )
        )
    `,
		metadata.MediaID,
		ownerID,
		metadata.ContentSHA256,
	).Scan(&duplicate)

	if err != nil {
		return err
	}

	if duplicate {
		return ErrPassportMediaDuplicate
	}

	tier, err := resolver.ResolvePassportMediaTier(
		ctx, tx, ownerID,
	)

	if err != nil {
		return err
	}

	usage, err := passportPortfolioUsage(
		ctx, tx, ownerID,
	)

	if err != nil {
		return err
	}

	requested := PassportMediaUsage{}

	if metadata.Format == "photo" {
		requested.Photos = 1
	} else {
		requested.Videos = 1
	}

	allowance := ResolvePassportMediaAllowance(tier)

	if err := allowance.CanAdd(
		usage, requested,
	); err != nil {
		return err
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
		metadata.MediaID,
		classification,
		metadata.Format,
		metadata.DurationSeconds,
		aiUsage,
		metadata.ContentSHA256,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}
