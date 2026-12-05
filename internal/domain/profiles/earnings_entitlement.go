package profiles

import (
	"context"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

var ErrEarningsSubscriptionRequired = errors.New(
	"earnings intelligence requires an eligible subscription",
)

func earningsTierAllowed(tier string) bool {
	return tier == "standard" || tier == "premium"
}

func (r *PassportRepository) AuthorizeEarningsIntelligence(
	ctx context.Context,
	ownerID uint,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := r.authorizeOwner(ctx, tx, ownerID); err != nil {
		return err
	}

	resolver := subscriptionaccess.PassportMediaAccessResolver{}

	tier, err := resolver.ResolvePassportMediaTier(
		ctx, tx, ownerID,
	)
	if err != nil {
		return err
	}

	if !earningsTierAllowed(tier) {
		return ErrEarningsSubscriptionRequired
	}

	return tx.Commit()
}
