package favorites

import (
	"context"
	"database/sql"
	"errors"
)

// AuthorizeTalentPoolApplicationInTransaction checks the
// persisted origin of an application before new commercial
// commitments are made.
//
// Ordinary marketplace applications remain unaffected.
func AuthorizeTalentPoolApplicationInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	applicationID uint,
) error {
	if tx == nil || applicationID == 0 {
		return ErrTalentForbidden
	}

	var entryID sql.NullInt64
	var companyID sql.NullInt64
	var clientID uint
	var cleanerID uint

	err := tx.QueryRowContext(ctx, `
        SELECT
            a.talent_pool_entry_id,
            j.company_id,
            j.client_id,
            a.cleaner_id
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        WHERE a.id = $1
        FOR SHARE OF a,j
    `, applicationID).Scan(
		&entryID,
		&companyID,
		&clientID,
		&cleanerID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrTalentForbidden
	}
	if err != nil {
		return err
	}

	if !entryID.Valid {
		return nil
	}

	if entryID.Int64 <= 0 ||
		!companyID.Valid ||
		companyID.Int64 <= 0 {
		return ErrTalentForbidden
	}

	var relationshipID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM company_talent_pool
        WHERE id = $1
          AND company_id = $2
          AND cleaner_id = $3
          AND status = 'accepted'
        FOR SHARE
    `,
		entryID.Int64,
		companyID.Int64,
		cleanerID,
	).Scan(&relationshipID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrTalentForbidden
	}
	if err != nil {
		return err
	}

	return AuthorizeTalentPoolOfferInTransaction(
		ctx,
		tx,
		clientID,
		uint(companyID.Int64),
		cleanerID,
	)
}

// AuthorizeTalentPoolBookingInTransaction prevents a new
// booking from bypassing persisted Talent Pool provenance
// by omitting its application identifier.
func AuthorizeTalentPoolBookingInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	jobID, clientID, cleanerID uint,
	applicationID *uint,
) error {
	if tx == nil ||
		jobID == 0 ||
		clientID == 0 ||
		cleanerID == 0 {
		return ErrTalentForbidden
	}

	var ownerID uint

	err := tx.QueryRowContext(ctx, `
        SELECT client_id
        FROM jobs
        WHERE id = $1
        FOR SHARE
    `, jobID).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrTalentForbidden
	}
	if err != nil {
		return err
	}

	if ownerID != clientID {
		return ErrTalentForbidden
	}

	if applicationID != nil {
		var matchingID uint

		err = tx.QueryRowContext(ctx, `
            SELECT id
            FROM applications
            WHERE id = $1
              AND job_id = $2
              AND cleaner_id = $3
            FOR SHARE
        `,
			*applicationID,
			jobID,
			cleanerID,
		).Scan(&matchingID)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrTalentForbidden
		}
		if err != nil {
			return err
		}

		if err := AuthorizeTalentPoolApplicationInTransaction(
			ctx, tx, matchingID,
		); err != nil {
			return err
		}
	}

	// A Talent Pool-origin application must not be
	// bypassed through an unattributed booking.
	var requiredApplicationID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM applications
        WHERE job_id = $1
          AND cleaner_id = $2
          AND talent_pool_entry_id IS NOT NULL
        ORDER BY id
        LIMIT 1
        FOR SHARE
    `, jobID, cleanerID).Scan(&requiredApplicationID)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if err == nil {
		if applicationID == nil ||
			*applicationID != requiredApplicationID {
			return ErrTalentForbidden
		}

		return nil
	}

	// Also prevent direct booking from bypassing an
	// invitation that has not yet produced an application.
	var invitationID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM job_invitations
        WHERE job_id = $1
          AND cleaner_id = $2
          AND talent_pool_entry_id IS NOT NULL
        ORDER BY id
        LIMIT 1
        FOR SHARE
    `, jobID, cleanerID).Scan(&invitationID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}

	// A persisted Talent Pool invitation requires a
	// corresponding attributed application.
	return ErrTalentForbidden
}
