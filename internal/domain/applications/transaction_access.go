package applications

import (
	"context"
	"database/sql"

	subscriptionaccess "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func ensureTransactionalApplicationAccess(
	ctx context.Context,
	tx *sql.Tx,
	cleanerID uint,
) error {
	if tx == nil || cleanerID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	return evaluateApplicationAccess(
		ctx,
		cleanerID,
		func(ctx context.Context, userID uint) error {
			return subscriptionaccess.EnsureApplicationAccessInTransaction(
				ctx,
				tx,
				userID,
			)
		},
		func(ctx context.Context, userID uint) error {
			return usagedomain.EnsureApplicationAccessInTransaction(
				ctx,
				tx,
				userID,
			)
		},
	)
}
