package bookingsecurity

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

func LockJobAttribution(
	ctx context.Context,
	tx *sql.Tx,
	jobID uint,
	clientID uint,
	companyID *uint,
	propertyID *uint,
) error {
	if tx == nil || jobID == 0 || clientID == 0 {
		return ErrForbidden
	}

	var ownerID uint
	var currentCompany sql.NullInt64
	var currentProperty sql.NullInt64

	err := tx.QueryRowContext(
		ctx,
		`SELECT client_id, company_id, property_id
         FROM jobs
         WHERE id = $1
         FOR SHARE`,
		jobID,
	).Scan(
		&ownerID,
		&currentCompany,
		&currentProperty,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return fmt.Errorf(
			"lock booking job: %w",
			err,
		)
	}

	if ownerID != clientID ||
		!matchesAttribution(currentCompany, companyID) ||
		!matchesAttribution(currentProperty, propertyID) {
		return ErrForbidden
	}

	return nil
}

func matchesAttribution(
	current sql.NullInt64,
	expected *uint,
) bool {
	if expected == nil {
		return !current.Valid
	}

	return *expected != 0 &&
		current.Valid &&
		current.Int64 > 0 &&
		uint64(current.Int64) == uint64(*expected)
}
