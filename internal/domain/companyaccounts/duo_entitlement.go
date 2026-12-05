package companyaccounts

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

var ErrDuoSubscriptionRequired = errors.New(
	"Duo intelligence requires Standard or Premium access",
)

func duoIntelligenceTierAllowed(tier string) bool {
	return tier == "standard" || tier == "premium"
}

func (r *SQLRepository) AuthorizeDuoIntelligence(
	ctx context.Context,
	companyID, requesterID uint,
) error {
	if companyID == 0 || requesterID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var ownerID uint

	err = tx.QueryRowContext(ctx, `
        SELECT c.owner_id
        FROM companies c
        JOIN users owner ON owner.id = c.owner_id
        JOIN company_members requester
          ON requester.company_id = c.id
         AND requester.user_id = $2
        JOIN users actor ON actor.id = requester.user_id
        WHERE c.id = $1
          AND c.account_type = 'duo'
          AND owner.role = 'cleaner'
          AND owner.account_family = 'duo'
          AND owner.account_status = 'active'
          AND actor.account_status = 'active'
          AND actor.role = 'cleaner'
          AND requester.status = 'active'
          AND (
              (requester.role = 'owner'
               AND actor.id = c.owner_id)
              OR
              (requester.role = 'cleaner'
               AND actor.id <> c.owner_id)
          )
        FOR SHARE OF c, owner, requester, actor
    `, companyID, requesterID).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	resolver := subscriptionaccess.PassportMediaAccessResolver{}

	tier, err := resolver.ResolvePassportMediaTier(
		ctx, tx, ownerID,
	)

	if err != nil {
		return err
	}

	if !duoIntelligenceTierAllowed(tier) {
		return ErrDuoSubscriptionRequired
	}

	return tx.Commit()
}
