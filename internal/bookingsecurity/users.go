package bookingsecurity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// LockBookingUsers protects booking participants against
// concurrent deletion. Locks are acquired in ascending ID order.
func LockBookingUsers(
	ctx context.Context,
	tx *sql.Tx,
	clientID uint,
	cleanerID uint,
) error {
	if tx == nil || clientID == 0 || cleanerID == 0 {
		return ErrForbidden
	}

	first := clientID
	second := cleanerID

	if first > second {
		first, second = second, first
	}

	if err := lockBookingUser(ctx, tx, first); err != nil {
		return err
	}

	if second != first {
		if err := lockBookingUser(ctx, tx, second); err != nil {
			return err
		}
	}

	return nil
}

func lockBookingUser(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	var lockedID uint

	err := tx.QueryRowContext(
		ctx,
		`SELECT id
         FROM users
         WHERE id = $1
           AND account_status = 'active'
         FOR SHARE`,
		userID,
	).Scan(&lockedID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return fmt.Errorf(
			"lock booking participant: %w",
			err,
		)
	}

	if lockedID != userID {
		return ErrForbidden
	}

	return nil
}
