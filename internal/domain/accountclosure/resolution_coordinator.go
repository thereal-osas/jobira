package accountclosure

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

var ErrResolutionBusy = errors.New(
	"subscription cancellation resolution already in progress",
)

const resolutionExecutionTimeout = 30 * time.Second

type ResolutionCoordinator struct {
	db       *sql.DB
	workflow *ClosureResolutionWorkflow
}

func NewResolutionCoordinator(
	db *sql.DB,
	workflow *ClosureResolutionWorkflow,
) *ResolutionCoordinator {
	return &ResolutionCoordinator{
		db:       db,
		workflow: workflow,
	}
}

func (c *ResolutionCoordinator) Resolve(
	ctx context.Context,
	userID uint,
	subscriptionID string,
) (SubscriptionCancellationEvidence, error) {
	return c.resolve(ctx, userID, subscriptionID, 0, "")
}

func (c *ResolutionCoordinator) ResolveByAdmin(
	ctx context.Context,
	userID uint,
	subscriptionID string,
	adminID uint,
	reason string,
) (SubscriptionCancellationEvidence, error) {
	reason = strings.TrimSpace(reason)

	if adminID == 0 || userID == 0 ||
		adminID == userID || reason == "" ||
		utf8.RuneCountInString(reason) > 2000 {
		return SubscriptionCancellationEvidence{},
			ErrClosureSupportForbidden
	}

	return c.resolve(
		ctx, userID, subscriptionID, adminID, reason,
	)
}

func (c *ResolutionCoordinator) resolve(
	ctx context.Context,
	userID uint,
	subscriptionID string,
	adminID uint,
	reason string,
) (SubscriptionCancellationEvidence, error) {
	empty := SubscriptionCancellationEvidence{}

	if c == nil || c.db == nil || c.workflow == nil {
		return empty, ErrResolutionUnavailable
	}

	if userID == 0 ||
		!strings.HasPrefix(subscriptionID, "sub_") ||
		len(subscriptionID) <= 4 ||
		strings.TrimSpace(subscriptionID) != subscriptionID {
		return empty, ErrInvalidSubscription
	}

	if err := ctx.Err(); err != nil {
		return empty, err
	}

	ctx, cancel := context.WithTimeout(
		ctx, resolutionExecutionTimeout,
	)
	defer cancel()

	tx, err := c.db.BeginTx(ctx, nil)
	if err != nil {
		return empty, err
	}

	defer tx.Rollback()

	if adminID != 0 {
		var authorized bool

		err = tx.QueryRowContext(ctx, `
            SELECT role = 'admin'
                AND account_status = 'active'
            FROM users
            WHERE id = $1
            FOR SHARE
        `, adminID).Scan(&authorized)

		if errors.Is(err, sql.ErrNoRows) {
			return empty, ErrClosureSupportForbidden
		}

		if err != nil {
			return empty, err
		}

		if !authorized {
			return empty, ErrClosureSupportForbidden
		}

		repo, ok := c.workflow.store.(*SQLRepository)
		if !ok || repo == nil || repo.db != c.db {
			return empty, ErrResolutionUnavailable
		}
	}

	var acquired bool

	err = tx.QueryRowContext(ctx, `
    SELECT pg_try_advisory_xact_lock(
        hashtextextended($1::text, 0)
    )
`, "jobira:closure:subscription:"+subscriptionID).Scan(&acquired)

	if err == nil && !acquired {
		return empty, ErrResolutionBusy
	}

	if err != nil {
		return empty, err
	}

	workflow := c.workflow

	if repo, ok := workflow.store.(*SQLRepository); ok {
		if repo == nil || repo.db != c.db {
			return empty, ErrResolutionUnavailable
		}

		workflow = NewClosureResolutionWorkflow(
			&closureResolutionTxStore{tx: tx},
			workflow.resolver,
		)
	}

	evidence, err := workflow.Resolve(
		ctx, userID, subscriptionID,
	)

	if err != nil {
		return empty, err
	}

	if adminID != 0 {
		err = adminaudit.Record(ctx, tx, adminaudit.Entry{
			AdminUserID: adminID,
			Action:      "account_closure_subscription_resolved",
			TargetType:  "user",
			TargetID:    userID,
			Reason:      reason,
			NewState: map[string]string{
				"subscription_id": evidence.SubscriptionID,
				"provider_status": evidence.Status,
				"cancel_at_period_end": strconv.FormatBool(
					evidence.CancelAtPeriodEnd,
				),
				"cancel_at": strconv.FormatInt(
					evidence.CancelAt, 10,
				),
			},
		})

		if err != nil {
			return empty, err
		}
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return evidence, nil
}
