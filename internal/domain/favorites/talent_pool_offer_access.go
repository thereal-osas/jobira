package favorites

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

// AuthorizeTalentPoolOfferInTransaction validates a new Talent Pool
// offer inside the transaction responsible for creating that offer.
// It must not be applied to ordinary marketplace bookings or
// existing confirmed booking lifecycle operations.
func AuthorizeTalentPoolOfferInTransaction(
	ctx context.Context,
	tx *sql.Tx,
	actorID, companyID, cleanerID uint,
) error {
	if tx == nil || actorID == 0 ||
		companyID == 0 || cleanerID == 0 ||
		actorID == cleanerID {
		return ErrInvalidInput
	}

	ownerID, err := talentCompanyOwner(
		ctx, tx, companyID, actorID,
	)
	if err != nil {
		return err
	}

	if ownerID == cleanerID {
		return ErrTalentForbidden
	}

	if err := talentCleaner(
		ctx, tx, cleanerID,
	); err != nil {
		return err
	}

	var relationshipID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM company_talent_pool
        WHERE company_id = $1
          AND cleaner_id = $2
          AND status = 'accepted'
        FOR SHARE
    `, companyID, cleanerID).Scan(&relationshipID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrTalentForbidden
	}
	if err != nil {
		return err
	}

	if err := ensureTalentManagement(
		ctx, tx, ownerID,
	); err != nil {
		return err
	}

	access, err :=
		subscriptionaccess.GetCleanerTalentPoolAccessInTransaction(
			ctx, tx, cleanerID,
		)
	if err != nil {
		return err
	}

	if !access.Eligible {
		return ErrCleanerTalentSubscription
	}

	if err := talentBlocked(
		ctx, tx, ownerID, actorID, cleanerID,
	); err != nil {
		return err
	}

	var internalMember bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM company_members
            WHERE company_id = $1
              AND user_id = $2
              AND status = 'active'
        )
    `, companyID, cleanerID).Scan(&internalMember)

	if err != nil {
		return err
	}

	if internalMember {
		return ErrTalentForbidden
	}

	return nil
}
