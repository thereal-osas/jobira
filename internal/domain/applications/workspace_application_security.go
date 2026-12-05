package applications

import (
	"context"
	"database/sql"
	"errors"
)

func applicationAccountAllowed(
	role string,
	family string,
	status string,
	ownsWorkspace bool,
) bool {
	if status != "active" {
		return false
	}

	switch family {
	case "solo":
		return role == "cleaner"
	case "duo", "small_team":
		return role == "cleaner" && ownsWorkspace
	case "company":
		return role == "company" && ownsWorkspace
	default:
		return false
	}
}

func authorizeApplicationAccount(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	if ctx == nil || tx == nil || userID == 0 {
		return ErrInvalidInput
	}

	var role, family, status string

	err := tx.QueryRowContext(ctx, `
        SELECT role,
               COALESCE(account_family, ''),
               account_status
        FROM users
        WHERE id = $1
        FOR SHARE
    `, userID).Scan(&role, &family, &status)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrInvalidInput
	}

	if err != nil {
		return err
	}

	ownsWorkspace := false

	if status == "active" &&
		(family == "duo" ||
			family == "small_team" ||
			family == "company") {

		var workspaceID uint

		err = tx.QueryRowContext(ctx, `
            SELECT id
            FROM companies
            WHERE owner_id = $1
              AND account_type = $2
            ORDER BY id
            LIMIT 1
            FOR SHARE
        `, userID, family).Scan(&workspaceID)

		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		ownsWorkspace = err == nil && workspaceID != 0
	}

	if !applicationAccountAllowed(
		role, family, status, ownsWorkspace,
	) {
		return ErrInvalidInput
	}

	return nil
}
