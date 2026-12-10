package bookingsecurity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

var ErrForbidden = errors.New(
	"booking permission denied",
)

func LockPermissions(
	ctx context.Context,
	tx *sql.Tx,
	clientID uint,
	companyID *uint,
	propertyID *uint,
) error {
	if tx == nil || clientID == 0 {
		return ErrForbidden
	}

	if companyID != nil && *companyID == 0 {
		return ErrForbidden
	}

	if propertyID != nil && *propertyID == 0 {
		return ErrForbidden
	}

	var companyOwnerID uint

	if companyID != nil {
		err := tx.QueryRowContext(
			ctx,
			`SELECT owner_id
             FROM companies
             WHERE id = $1
             FOR SHARE`,
			*companyID,
		).Scan(&companyOwnerID)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}

		if err != nil {
			return fmt.Errorf(
				"lock booking company: %w",
				err,
			)
		}

		var role string
		var status string

		err = tx.QueryRowContext(
			ctx,
			`SELECT role, status
             FROM company_members
             WHERE company_id = $1
               AND user_id = $2
             FOR SHARE`,
			*companyID,
			clientID,
		).Scan(&role, &status)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrForbidden
		}

		if err != nil {
			return fmt.Errorf(
				"lock booking membership: %w",
				err,
			)
		}

		if status != "active" ||
			(role != "owner" && role != "admin") {
			return ErrForbidden
		}
	}

	if propertyID == nil {
		return nil
	}

	var ownerID uint
	var propertyCompanyID sql.NullInt64
	var active bool

	err := tx.QueryRowContext(
		ctx,
		`SELECT owner_user_id,
                company_id,
                is_active
         FROM property_profiles
         WHERE id = $1
         FOR SHARE`,
		*propertyID,
	).Scan(
		&ownerID,
		&propertyCompanyID,
		&active,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return fmt.Errorf(
			"lock booking property: %w",
			err,
		)
	}

	if !active {
		return ErrForbidden
	}

	if companyID == nil {
		if propertyCompanyID.Valid ||
			ownerID != clientID {
			return ErrForbidden
		}

		return nil
	}

	if !propertyCompanyID.Valid ||
		propertyCompanyID.Int64 <= 0 ||
		uint64(propertyCompanyID.Int64) != uint64(*companyID) ||
		companyOwnerID != clientID {
		return ErrForbidden
	}

	return nil
}
