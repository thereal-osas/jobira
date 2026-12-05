package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
	"unicode/utf8"
)

const MaxCleaningPreferenceLength = 4000

type PropertyCleaningMemory struct {
	PropertyID           uint      `json:"property_id"`
	PropertyName         string    `json:"property_name"`
	CleaningInstructions string    `json:"cleaning_instructions"`
	UpdatedAt            time.Time `json:"updated_at"`
}

type CleaningPreferenceRequest struct {
	CleaningInstructions string `json:"cleaning_instructions"`
}

func normalizeCleaningPreferences(
	req CleaningPreferenceRequest,
) (CleaningPreferenceRequest, error) {
	req.CleaningInstructions =
		strings.TrimSpace(req.CleaningInstructions)

	if !utf8.ValidString(req.CleaningInstructions) ||
		strings.ContainsRune(req.CleaningInstructions, 0) ||
		utf8.RuneCountInString(req.CleaningInstructions) >
			MaxCleaningPreferenceLength {
		return req, ErrInvalidInput
	}

	return req, nil
}

func (r *SQLRepository) GetPropertyCleaningMemory(
	ctx context.Context,
	ownerID, propertyID uint,
) (PropertyCleaningMemory, error) {
	var result PropertyCleaningMemory

	if ownerID == 0 || propertyID == 0 {
		return result, ErrInvalidInput
	}

	err := r.db.QueryRowContext(ctx, `
        SELECT
            p.id,
            p.name,
            COALESCE(p.cleaning_instructions, ''),
            p.updated_at
        FROM property_profiles p
        JOIN users u ON u.id = p.owner_user_id
        WHERE p.id = $1
          AND p.owner_user_id = $2
          AND p.company_id IS NULL
          AND p.is_active = TRUE
          AND (
              p.property_purpose = 'personal_cleaning'
              OR p.property_purpose IS NULL
          )
          AND u.role = 'client'
          AND u.account_family = 'household'
          AND u.account_status = 'active'
    `, propertyID, ownerID).Scan(
		&result.PropertyID,
		&result.PropertyName,
		&result.CleaningInstructions,
		&result.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrPropertyNotFound
	}

	return result, err
}

func (r *SQLRepository) UpdateCleaningPreferences(
	ctx context.Context,
	ownerID, propertyID uint,
	req CleaningPreferenceRequest,
) (PropertyCleaningMemory, error) {
	var result PropertyCleaningMemory

	if ownerID == 0 || propertyID == 0 {
		return result, ErrInvalidInput
	}

	req, err := normalizeCleaningPreferences(req)
	if err != nil {
		return result, err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()

	var authorizedOwner uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE id = $1
          AND role = 'client'
          AND account_family = 'household'
          AND account_status = 'active'
        FOR SHARE
    `, ownerID).Scan(&authorizedOwner)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrPropertyNotFound
	}

	if err != nil {
		return result, err
	}

	err = tx.QueryRowContext(ctx, `
        UPDATE property_profiles AS p
        SET cleaning_instructions = NULLIF($3, ''),
            updated_at = NOW()
        WHERE p.id = $1
          AND p.owner_user_id = $2
          AND p.company_id IS NULL
          AND p.is_active = TRUE
          AND (
              p.property_purpose = 'personal_cleaning'
              OR p.property_purpose IS NULL
          )
        RETURNING
            p.id,
            p.name,
            COALESCE(p.cleaning_instructions, ''),
            p.updated_at
    `, propertyID, authorizedOwner,
		req.CleaningInstructions,
	).Scan(
		&result.PropertyID,
		&result.PropertyName,
		&result.CleaningInstructions,
		&result.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrPropertyNotFound
	}

	if err != nil {
		return result, err
	}

	if err := tx.Commit(); err != nil {
		return PropertyCleaningMemory{}, err
	}

	return result, nil
}
