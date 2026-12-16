package accountclosure

import (
	"context"
	"database/sql"
	"errors"
)

type ClosureAccountStatusChecker struct {
	db *sql.DB
}

func NewClosureAccountStatusChecker(
	db *sql.DB,
) *ClosureAccountStatusChecker {
	return &ClosureAccountStatusChecker{db: db}
}

// IsActive implements the authentication middleware contract.
// This checker must only be used for protected closure routes.
func (c *ClosureAccountStatusChecker) IsActive(
	ctx context.Context,
	userID uint,
) (bool, error) {
	if c == nil || c.db == nil || userID == 0 {
		return false, ErrAccountNotFound
	}

	var state State

	err := c.db.QueryRowContext(ctx, `
        SELECT account_status
        FROM users
        WHERE id = $1
    `, userID).Scan(&state)

	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrAccountNotFound
	}

	if err != nil {
		return false, err
	}

	return allowsClosureAuthentication(state), nil
}

func allowsClosureAuthentication(state State) bool {
	return state == StateActive ||
		state == StateClosing ||
		state == StateClosed
}
