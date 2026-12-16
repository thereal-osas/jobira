package accountclosure

import (
	"context"
	"database/sql"
	"errors"
)

type ExistingWorkAccountStatusChecker struct {
	db *sql.DB
}

func NewExistingWorkAccountStatusChecker(
	db *sql.DB,
) *ExistingWorkAccountStatusChecker {
	return &ExistingWorkAccountStatusChecker{db: db}
}

func allowsExistingWorkAuthentication(status string) bool {
	return status == "active" || status == "closing"
}

func (c *ExistingWorkAccountStatusChecker) IsActive(
	ctx context.Context,
	userID uint,
) (bool, error) {
	if c == nil || c.db == nil || userID == 0 {
		return false, ErrAccountNotFound
	}

	var status string

	err := c.db.QueryRowContext(ctx, `
        SELECT account_status
        FROM users
        WHERE id=$1
    `, userID).Scan(&status)

	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrAccountNotFound
	}

	if err != nil {
		return false, err
	}

	return allowsExistingWorkAuthentication(status), nil
}
