package profilemedia

import (
	"context"
	"database/sql"
)

const mediaSelectColumns = `
	id,
	owner_user_id,
	company_id,
	media_type,
	url,
	caption,
	sort_order,
	moderation_status,
	COALESCE(moderation_provider, ''),
	COALESCE(moderation_reason, ''),
	moderation_score,
	moderated_at,
	moderated_by,
	moderation_attempts,
	created_at,
	updated_at,
	storage_key
`

func (r *SQLRepository) GetByIDWithModeration(
	ctx context.Context,
	id uint,
) (*ProfileMedia, error) {
	if id == 0 {
		return nil, ErrInvalidInput
	}

	rows, err := r.db.QueryContext(
		ctx,
		`
		SELECT `+mediaSelectColumns+`
		FROM profile_media
		WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND id = $1
		`,
		id,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	items, err := scanModeratedMediaRows(rows)
	if err != nil {
		return nil, err
	}

	if len(items) == 0 {
		return nil, ErrMediaNotFound
	}

	return &items[0], nil
}

// ListApprovedByUserID returns only approved images.
// This is intended for public cleaner profiles.
func (r *SQLRepository) ListApprovedByUserID(ctx context.Context, userID uint,
) ([]ProfileMedia, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	rows, err := r.db.QueryContext(
		ctx,
		`
		SELECT `+mediaSelectColumns+`
		FROM profile_media
		WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND owner_user_id = $1
			AND moderation_status = 'approved'
		ORDER BY media_type, sort_order, created_at
		`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanModeratedMediaRows(rows)
}

// ListApprovedByCompanyID returns approved company images.
func (r *SQLRepository) ListApprovedByCompanyID(ctx context.Context, companyID uint,
) ([]ProfileMedia, error) {
	if companyID == 0 {
		return nil, ErrInvalidInput
	}

	rows, err := r.db.QueryContext(
		ctx,
		`
		SELECT `+mediaSelectColumns+`
		FROM profile_media
		WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND company_id = $1
			AND moderation_status = 'approved'
		ORDER BY media_type, sort_order, created_at
		`,
		companyID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanModeratedMediaRows(rows)
}

// ListAllByUserID includes pending, approved and rejected images.
// Only authenticated owner-facing handlers shou;d call this.
func (r *SQLRepository) ListAllByUserID(
	ctx context.Context, userID uint,
) ([]ProfileMedia, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	rows, err := r.db.QueryContext(
		ctx,
		`
		SELECT `+mediaSelectColumns+`
		FROM profile_media
		WHERE NOT EXISTS (
            SELECT 1
            FROM passport_portfolio_media ppm
            WHERE ppm.media_id = profile_media.id
        )
        AND owner_user_id = $1
		ORDER BY media_type, sort_order, created_at
		`,
		userID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	return scanModeratedMediaRows(rows)
}

func scanModeratedMediaRows(
	rows *sql.Rows,
) ([]ProfileMedia, error) {
	items := make([]ProfileMedia, 0)

	for rows.Next() {
		var media ProfileMedia

		var ownerID sql.NullInt64
		var companyID sql.NullInt64
		var moderatedBy sql.NullInt64
		var moderationScore sql.NullFloat64
		var moderatedAt sql.NullTime
		var storageKey sql.NullString

		err := rows.Scan(
			&media.ID,                 // 1
			&ownerID,                  // 2
			&companyID,                // 3
			&media.MediaType,          // 4
			&media.URL,                // 5
			&media.Caption,            // 6
			&media.SortOrder,          // 7
			&media.ModerationStatus,   // 8
			&media.ModerationProvider, // 9
			&media.ModerationReason,   // 10
			&moderationScore,          // 11
			&moderatedAt,              // 12
			&moderatedBy,              // 13
			&media.ModerationAttempts, // 14
			&media.CreatedAt,          // 15
			&media.UpdatedAt,          // 16
			&media.StorageKey,         // 17
		)
		if err != nil {
			return nil, err
		}

		if ownerID.Valid {
			id := uint(ownerID.Int64)
			media.OwnerUserID = &id
		}

		if companyID.Valid {
			id := uint(companyID.Int64)
			media.CompanyID = &id
		}

		if moderatedBy.Valid {
			id := uint(moderatedBy.Int64)
			media.ModeratedBy = &id
		}

		if moderationScore.Valid {
			score := moderationScore.Float64
			media.ModerationScore = &score
		}

		if moderatedAt.Valid {
			value := moderatedAt.Time
			media.ModeratedAt = &value
		}

		if storageKey.Valid {
			media.StorageKey = storageKey.String
		}

		items = append(items, media)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return items, nil
}
