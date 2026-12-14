package accountclosure

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"strings"
	"unicode/utf8"
)

// CompleteProtectedClosure is an internal persistence operation.
// Do not expose until concurrent obligation creation and payment
// cancellation protections have been integrated.
func (r *SQLRepository) completeProtectedClosure(
	ctx context.Context,
	userID uint,
	adminID uint,
	reason string,
) (State, error) {
	if userID == 0 {
		return "", ErrAccountNotFound
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelSerializable,
	})
	if err != nil {
		return "", err
	}
	defer tx.Rollback()

	if adminID != 0 {
		if adminID == userID ||
			strings.TrimSpace(reason) == "" ||
			utf8.RuneCountInString(reason) > 2000 {
			return "", ErrClosureSupportForbidden
		}

		var authorized bool

		err = tx.QueryRowContext(ctx, `
            SELECT role = 'admin'
                AND account_status = 'active'
            FROM users
            WHERE id = $1
            FOR SHARE
        `, adminID).Scan(&authorized)

		if errors.Is(err, sql.ErrNoRows) {
			return "", ErrClosureSupportForbidden
		}

		if err != nil {
			return "", err
		}

		if !authorized {
			return "", ErrClosureSupportForbidden
		}
	}

	var current State

	err = tx.QueryRowContext(ctx, `
        SELECT account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, userID).Scan(&current)

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrAccountNotFound
	}
	if err != nil {
		return "", err
	}

	if current == StateClosed {
		if err := tx.Commit(); err != nil {
			return current, err
		}
		return current, nil
	}

	if current != StateClosing {
		return current, ErrInvalidState
	}

	var counts [8]int64

	err = tx.QueryRowContext(
		ctx, financialObligationsQuery, userID,
	).Scan(
		&counts[0], &counts[1],
		&counts[2], &counts[3],
		&counts[4], &counts[5],
		&counts[6], &counts[7],
	)
	if err != nil {
		return current, err
	}

	for _, count := range counts {
		if count < 0 {
			return current, ErrInvalidObligations
		}
	}

	for _, count := range counts {
		if count > 0 {
			return current, ErrOutstandingObligations
		}
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE users
        SET account_status = 'closed',
            closure_completed_at = NOW(),
            updated_at = NOW()
        WHERE id = $1
          AND account_status = 'closing'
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

	if adminID != 0 {
		err = adminaudit.Record(ctx, tx, adminaudit.Entry{
			AdminUserID: adminID,
			Action:      "account_closure_completed",
			TargetType:  "user",
			TargetID:    userID,
			Reason:      reason,
			PreviousState: map[string]string{
				"account_status": "closing",
			},
			NewState: map[string]string{
				"account_status": "closed",
			},
		})

		if err != nil {
			return current, err
		}
	}

	if err := tx.Commit(); err != nil {
		return current, err
	}

	return StateClosed, nil
}

var ErrClosureSupportForbidden = errors.New(
	"account closure support operation forbidden",
)

func (r *SQLRepository) CompleteProtectedClosure(
	ctx context.Context,
	userID uint,
) (State, error) {
	return r.completeProtectedClosure(ctx, userID, 0, "")
}

func (r *SQLRepository) CompleteProtectedClosureByAdmin(
	ctx context.Context,
	userID uint,
	adminID uint,
	reason string,
) (State, error) {
	if adminID == 0 || userID == 0 ||
		adminID == userID ||
		strings.TrimSpace(reason) == "" ||
		utf8.RuneCountInString(reason) > 2000 {
		return "", ErrClosureSupportForbidden
	}

	return r.completeProtectedClosure(
		ctx, userID, adminID, strings.TrimSpace(reason),
	)
}
