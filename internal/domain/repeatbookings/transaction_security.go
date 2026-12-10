package repeatbookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
)

func lockBookAgainSecurity(
	ctx context.Context,
	tx *sql.Tx,
	input BookAgainTransaction,
) error {
	if err := bookingsecurity.LockBookingUsers(
		ctx,
		tx,
		input.ClientID,
		input.CleanerID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}

		return err
	}

	if err := bookingsecurity.LockPermissions(
		ctx,
		tx,
		input.ClientID,
		input.HiringCompanyID,
		input.PropertyID,
	); err != nil {
		if errors.Is(err, bookingsecurity.ErrForbidden) {
			return ErrForbidden
		}

		return err
	}

	// Lock the referenced job without requiring its current
	// attribution to match historical booking attribution.
	var jobID uint

	err := tx.QueryRowContext(
		ctx,
		`SELECT id FROM jobs WHERE id = $1 FOR KEY SHARE`,
		input.JobID,
	).Scan(&jobID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return fmt.Errorf("lock repeat booking job: %w", err)
	}

	if jobID != input.JobID {
		return ErrForbidden
	}

	var clientID, cleanerID, originalJobID uint
	var propertyID, companyID, applicationID sql.NullInt64
	var status string

	err = tx.QueryRowContext(
		ctx,
		`
        SELECT
            client_id,
            cleaner_id,
            job_id,
            property_id,
            hiring_company_id,
            application_id,
            status
        FROM bookings
        WHERE id = $1
        FOR SHARE
        `,
		input.OriginalBookingID,
	).Scan(
		&clientID,
		&cleanerID,
		&originalJobID,
		&propertyID,
		&companyID,
		&applicationID,
		&status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return fmt.Errorf("lock original booking: %w", err)
	}

	if clientID != input.ClientID ||
		cleanerID != input.CleanerID ||
		originalJobID != input.JobID {
		return ErrForbidden
	}

	if status != "closed" && status != "completed" {
		return ErrForbidden
	}

	if !matchesRepeatAttribution(propertyID, input.PropertyID) ||
		!matchesRepeatAttribution(companyID, input.HiringCompanyID) ||
		!matchesRepeatAttribution(applicationID, input.ApplicationID) {
		return ErrForbidden
	}

	return nil
}

func matchesRepeatAttribution(
	current sql.NullInt64,
	expected *uint,
) bool {
	if expected == nil {
		return !current.Valid
	}

	return current.Valid &&
		current.Int64 > 0 &&
		uint64(current.Int64) == uint64(*expected)
}
