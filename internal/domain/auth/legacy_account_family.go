package auth

import (
	"context"
	"database/sql"
	"errors"
)

var ErrAccountFamilyConflict = errors.New(
	"account family selection is not permitted",
)

type legacyFamilySelector interface {
	SelectLegacyAccountFamily(
		ctx context.Context,
		userID uint,
		role string,
		family string,
	) error
}

func validateLegacyFamilySelection(
	user *User,
	requested string,
) (string, string, error) {
	family, role, err := resolveRegistrationFamily(requested)

	if err != nil || family == "" {
		return "", "", ErrInvalidInput
	}

	if user == nil || user.ID == 0 {
		return "", "", ErrAccountFamilyConflict
	}

	if user.AccountStatus != "active" {
		return "", "", ErrAccountFamilyConflict
	}

	if user.AccountFamily != "" {
		return "", "", ErrAccountFamilyConflict
	}

	if user.Role != "user" && user.Role != role {
		return "", "", ErrAccountFamilyConflict
	}

	return family, role, nil
}

func (r *SQLRepository) SelectLegacyAccountFamily(
	ctx context.Context,
	userID uint,
	role string,
	family string,
) error {
	expectedFamily, expectedRole, err :=
		resolveRegistrationFamily(family)

	if err != nil ||
		userID == 0 ||
		expectedFamily == "" ||
		expectedFamily != family ||
		expectedRole != role {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var user User
	user.ID = userID

	err = tx.QueryRowContext(ctx, `
        SELECT role,
               COALESCE(account_family, ''),
               account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, userID).Scan(
		&user.Role,
		&user.AccountFamily,
		&user.AccountStatus,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccountFamilyConflict
	}
	if err != nil {
		return err
	}

	if _, _, err := validateLegacyFamilySelection(
		&user, family,
	); err != nil {
		return err
	}

	var hasEvidence bool

	err = tx.QueryRowContext(ctx, `
        SELECT
            EXISTS (
                SELECT 1 FROM user_subscriptions
                WHERE user_id = $1
            )
            OR EXISTS (
                SELECT 1 FROM companies
                WHERE owner_id = $1
            )
            OR EXISTS (
                SELECT 1 FROM company_members
                WHERE user_id = $1
            )
    `, userID).Scan(&hasEvidence)

	if err != nil {
		return err
	}

	if hasEvidence {
		return ErrAccountFamilyConflict
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE users
        SET role = $2,
            account_family = $3,
            updated_at = NOW()
        WHERE id = $1
          AND account_family IS NULL
          AND account_status = 'active'
          AND role IN ('user', $2)
    `, userID, role, family)

	if err != nil {
		var state interface {
			SQLState() string
		}

		if errors.As(err, &state) &&
			state.SQLState() == "23514" {
			return ErrAccountFamilyConflict
		}

		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrAccountFamilyConflict
	}

	return tx.Commit()
}
