package applications

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
)

// resolveTalentPoolApplicationProvenance derives the origin
// from persisted invitations inside the application transaction.
func resolveTalentPoolApplicationProvenance(
	ctx context.Context,
	tx *sql.Tx,
	jobID, clientID, cleanerID uint,
) (*uint, error) {
	var entryID uint
	var invitationClientID uint

	err := tx.QueryRowContext(ctx, `
        SELECT talent_pool_entry_id, client_id
        FROM job_invitations
        WHERE job_id = $1
          AND cleaner_id = $2
          AND talent_pool_entry_id IS NOT NULL
        FOR SHARE
    `, jobID, cleanerID).Scan(
		&entryID,
		&invitationClientID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	if entryID == 0 || invitationClientID != clientID {
		return nil, ErrForbidden
	}

	var companyID uint

	err = tx.QueryRowContext(ctx, `
        SELECT p.company_id
        FROM company_talent_pool p
        JOIN jobs j
          ON j.company_id = p.company_id
        WHERE p.id = $1
          AND p.cleaner_id = $2
          AND p.status = 'accepted'
          AND j.id = $3
          AND j.client_id = $4
        FOR SHARE OF p,j
    `,
		entryID,
		cleanerID,
		jobID,
		clientID,
	).Scan(&companyID)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrForbidden
	}
	if err != nil {
		return nil, err
	}

	err = favorites.AuthorizeTalentPoolOfferInTransaction(
		ctx,
		tx,
		clientID,
		companyID,
		cleanerID,
	)

	if err != nil {
		switch {
		case errors.Is(err, favorites.ErrTalentForbidden),
			errors.Is(err, favorites.ErrTalentSubscription),
			errors.Is(err, favorites.ErrCleanerTalentSubscription):
			return nil, ErrForbidden
		default:
			return nil, err
		}
	}

	return &entryID, nil
}
