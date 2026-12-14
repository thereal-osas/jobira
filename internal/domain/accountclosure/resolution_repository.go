package accountclosure

import (
	"context"
	"database/sql"
	"errors"
)

var _ ClosureResolutionStore = (*SQLRepository)(nil)

func (r *SQLRepository) LoadClosureSubscription(
	ctx context.Context,
	userID uint,
	subscriptionID string,
) (ClosureSubscriptionTarget, error) {
	return loadClosureSubscription(ctx, r.db, userID, subscriptionID)
}

type closureSubscriptionReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func loadClosureSubscription(
	ctx context.Context,
	reader closureSubscriptionReader,
	userID uint,
	subscriptionID string,
) (ClosureSubscriptionTarget, error) {
	var target ClosureSubscriptionTarget

	err := reader.QueryRowContext(ctx, `
        SELECT u.id,
               s.stripe_subscription_id,
               b.stripe_customer_id
        FROM users u
        JOIN user_subscriptions s
          ON s.user_id = u.id
        JOIN billing_customers b
          ON b.user_id = u.id
        WHERE u.id = $1
          AND u.account_status = 'closing'
          AND s.stripe_subscription_id = $2
    `, userID, subscriptionID).Scan(
		&target.UserID,
		&target.SubscriptionID,
		&target.CustomerID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ClosureSubscriptionTarget{},
			ErrInvalidSubscription
	}

	if err != nil {
		return ClosureSubscriptionTarget{}, err
	}

	return target, nil
}

func (r *SQLRepository) SaveClosureCancellation(
	ctx context.Context,
	target ClosureSubscriptionTarget,
	evidence SubscriptionCancellationEvidence,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := saveClosureCancellation(ctx, tx, target, evidence); err != nil {
		return err
	}

	return tx.Commit()
}

func saveClosureCancellation(
	ctx context.Context,
	tx *sql.Tx,
	target ClosureSubscriptionTarget,
	evidence SubscriptionCancellationEvidence,
) error {
	if target.UserID == 0 ||
		target.SubscriptionID != evidence.SubscriptionID ||
		target.CustomerID != evidence.CustomerID ||
		!cancellationConfirmed(evidence) {
		return ErrInvalidSubscription
	}

	var status string

	err := tx.QueryRowContext(ctx, `
        SELECT account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, target.UserID).Scan(&status)

	if err != nil {
		return err
	}

	if status != "closing" {
		return ErrResolutionUnavailable
	}

	var owned bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM user_subscriptions s
            JOIN billing_customers b
              ON b.user_id = s.user_id
            WHERE s.user_id = $1
              AND s.stripe_subscription_id = $2
              AND b.stripe_customer_id = $3
        )
    `, target.UserID,
		target.SubscriptionID,
		target.CustomerID,
	).Scan(&owned)

	if err != nil {
		return err
	}

	if !owned {
		return ErrInvalidSubscription
	}

	result, err := tx.ExecContext(ctx, `
        INSERT INTO account_closure_cancellation_evidence (
            stripe_subscription_id,
            user_id,
            stripe_customer_id,
            provider_status,
            cancel_at_period_end,
            cancel_at,
            verified_at
        )
        VALUES ($1,$2,$3,$4,$5,$6,NOW())
        ON CONFLICT (stripe_subscription_id)
        DO UPDATE SET
            provider_status = EXCLUDED.provider_status,
            cancel_at_period_end = EXCLUDED.cancel_at_period_end,
            cancel_at = EXCLUDED.cancel_at,
            verified_at = NOW()
        WHERE account_closure_cancellation_evidence.user_id
              = EXCLUDED.user_id
          AND account_closure_cancellation_evidence.stripe_customer_id
              = EXCLUDED.stripe_customer_id
          AND (
              account_closure_cancellation_evidence.provider_status
                  NOT IN ('canceled','incomplete_expired')
              OR EXCLUDED.provider_status
                  IN ('canceled','incomplete_expired')
          )
    `, target.SubscriptionID,
		target.UserID,
		target.CustomerID,
		evidence.Status,
		evidence.CancelAtPeriodEnd,
		evidence.CancelAt,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrResolutionUnavailable
	}

	return nil
}

type closureResolutionTxStore struct {
	tx *sql.Tx
}

var _ ClosureResolutionStore = (*closureResolutionTxStore)(nil)

func (s *closureResolutionTxStore) LoadClosureSubscription(
	ctx context.Context,
	userID uint,
	subscriptionID string,
) (ClosureSubscriptionTarget, error) {
	var status string

	err := s.tx.QueryRowContext(ctx, `
        SELECT account_status
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, userID).Scan(&status)

	if errors.Is(err, sql.ErrNoRows) {
		return ClosureSubscriptionTarget{}, ErrInvalidSubscription
	}

	if err != nil {
		return ClosureSubscriptionTarget{}, err
	}

	if status != "closing" {
		return ClosureSubscriptionTarget{}, ErrInvalidSubscription
	}

	return loadClosureSubscription(
		ctx, s.tx, userID, subscriptionID,
	)
}

func (s *closureResolutionTxStore) SaveClosureCancellation(
	ctx context.Context,
	target ClosureSubscriptionTarget,
	evidence SubscriptionCancellationEvidence,
) error {
	return saveClosureCancellation(
		ctx, s.tx, target, evidence,
	)
}
