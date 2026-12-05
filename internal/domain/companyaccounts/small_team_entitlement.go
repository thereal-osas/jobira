package companyaccounts

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

var ErrSmallTeamSubscriptionRequired = errors.New(
	"Small Team intelligence requires Standard or Premium access",
)

func smallTeamIntelligenceTierAllowed(tier string) bool {
	return tier == "standard" || tier == "premium"
}

func (r *SQLRepository) AuthorizeSmallTeamIntelligence(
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
        WHERE c.id = $1
          AND c.owner_id = $2
          AND c.account_type = 'small_team'
          AND owner.role = 'cleaner'
          AND owner.account_family = 'small_team'
          AND owner.account_status = 'active'
          AND requester.role = 'owner'
          AND requester.status = 'active'
        FOR SHARE OF c, owner, requester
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

	if !smallTeamIntelligenceTierAllowed(tier) {
		return ErrSmallTeamSubscriptionRequired
	}

	return tx.Commit()
}
