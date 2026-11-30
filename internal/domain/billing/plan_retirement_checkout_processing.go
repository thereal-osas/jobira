package billing

import (
	"context"
	"errors"
	"fmt"
)

type retirementCheckoutRecord struct {
	SessionID  string
	CustomerID string
}

type retirementCheckoutStore interface {
	listRetirementCheckouts(
		context.Context, uint,
	) ([]retirementCheckoutRecord, error)

	MarkCheckoutSessionExpired(
		context.Context, string,
	) error
}

func (r *SQLRepository) listRetirementCheckouts(
	ctx context.Context,
	planID uint,
) ([]retirementCheckoutRecord, error) {
	if planID == 0 {
		return nil, ErrInvalidInput
	}

	rows, err := r.db.QueryContext(ctx, `
        SELECT
            b.stripe_session_id,
            COALESCE(b.stripe_customer_id, '')
        FROM billing_checkout_sessions b
        JOIN subscription_plans p ON p.id = b.plan_id
        WHERE b.plan_id = $1
          AND p.is_active = FALSE
          AND b.status = 'created'
        ORDER BY b.id
    `, planID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	records := make([]retirementCheckoutRecord, 0)

	for rows.Next() {
		var record retirementCheckoutRecord

		if err := rows.Scan(
			&record.SessionID,
			&record.CustomerID,
		); err != nil {
			return nil, err
		}

		records = append(records, record)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return records, nil
}

func processRetirementCheckouts(
	ctx context.Context,
	store retirementCheckoutStore,
	client retirementCheckoutClient,
	planID uint,
) error {
	if store == nil || client == nil || planID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	records, err := store.listRetirementCheckouts(
		ctx, planID,
	)

	if err != nil {
		return err
	}

	var failures []error

	for _, record := range records {
		if err := ctx.Err(); err != nil {
			return errors.Join(
				append(failures, err)...,
			)
		}

		err := expireRetirementCheckout(
			ctx,
			client,
			record.SessionID,
			record.CustomerID,
		)

		if err != nil {
			failures = append(
				failures,
				fmt.Errorf(
					"checkout retirement: %w", err,
				),
			)

			continue
		}

		err = store.MarkCheckoutSessionExpired(
			ctx,
			record.SessionID,
		)

		if err != nil {
			failures = append(
				failures,
				fmt.Errorf(
					"checkout expiration persistence: %w",
					err,
				),
			)
		}
	}

	return errors.Join(failures...)
}

var _ retirementCheckoutStore = (*SQLRepository)(nil)
