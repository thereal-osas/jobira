package accountclosure

import (
	"context"
	"database/sql"
	"errors"
)

var ErrAccountNotFound = errors.New("account not found")

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Request(
	ctx context.Context,
	userID uint,
) (State, error) {
	if userID == 0 {
		return "", ErrAccountNotFound
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	var current State

	err = tx.QueryRowContext(ctx, `
        SELECT account_status
FROM users
WHERE id = $1
AND (
    (role = 'cleaner' AND account_family IN (
        'solo', 'duo', 'small_team'
    ))
    OR (
        role = 'company'
        AND account_family = 'company'
    )
    OR (
        role = 'recruiter'
        AND account_family = 'recruiter'
    )
    OR (
        role = 'client'
        AND account_family IN (
            'household', 'business_client'
        )
    )
)
FOR UPDATE
    `, userID).Scan(&current)

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAccountNotFound
	}
	if err != nil {
		return "", err
	}

	next, err := RequestClosure(current)
	if err != nil {
		return current, err
	}

	if next != current {
		result, err := tx.ExecContext(ctx, `
            UPDATE users
            SET account_status = 'closing',
                closure_requested_at = NOW(),
                updated_at = NOW()
            WHERE id = $1
              AND account_status = 'active'
        `, userID)

		if err != nil {
			return current, err
		}

		affected, err := result.RowsAffected()
		if err != nil {
			return current, err
		}

		if affected != 1 {
			return current, ErrInvalidState
		}
	}

	if next == StateClosing {
		if err := withdrawPendingTalentInvitations(
			ctx, tx, userID,
		); err != nil {
			return current, err
		}
	}
	if err := tx.Commit(); err != nil {
		return current, err
	}

	return next, nil
}

func withdrawPendingTalentInvitations(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	_, err := tx.ExecContext(ctx, `
        UPDATE company_talent_pool AS tp
        SET status = 'withdrawn',
            ended_at = NOW(),
            ended_by = $1,
            updated_at = NOW()
        WHERE tp.status = 'pending'
          AND (
              tp.cleaner_id = $1
              OR EXISTS (
                  SELECT 1
                  FROM companies AS c
                  WHERE c.id = tp.company_id
                    AND c.owner_id = $1
              )
          )
    `, userID)

	return err
}
