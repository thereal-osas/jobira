package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
)

// lockCompanyOwner must be called inside an active transaction.
//
// Locking the company row prevents a concurrent ownership update
// from completing until this transaction commits or rolls back.
func lockCompanyOwner(
	ctx context.Context,
	tx *sql.Tx,
	companyID uint,
	requesterID uint,
) error {
	var ownerID uint

	err := tx.QueryRowContext(
		ctx,
		`SELECT owner_id
         FROM companies
         WHERE id = $1
         FOR UPDATE`,
		companyID,
	).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanyNotFound
	}

	if err != nil {
		return err
	}

	if ownerID != requesterID {
		return ErrForbidden
	}

	return nil
}
