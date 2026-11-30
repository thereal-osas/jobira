package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"
)

// ReconcileVerifiedStripeCustomer atomically records a Stripe
// customer that has already passed ownership verification.
// Both the billing mapping and the creation attempt must commit
// togther. This method does not contact Stripe.
func (r *SQLRepository) ReconcileVerifiedStripeCustomer(
	ctx context.Context,
	userID uint,
	email string,
	stripeCustomerID string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Use the same user-level lock as UpsertBillingCustomer.
	// This serializes customer mapping operations for this user.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)
	if err != nil {
		return err
	}

	// Lock and recheck the attempt inside the transcation.
	// A service-level check alone cannot prevent races.
	var status string
	var attemptCustomerID sql.NullString

	err = tx.QueryRowContext(
		ctx,
		`SELECT status, stripe_customer_id
		FROM billing_customer_creation_attempts
		WHERE user_id = $1
		FOR UPDATE`,
		userID,
	).Scan(&status, &attemptCustomerID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCustomerConflict
	}
	if err != nil {
		return err
	}

	switch status {
	case "reconciliation_required", "created":
		// Eligible for reconciliation
	case "creating":
		return ErrCustomerCreationInProgress
	default:
		return ErrCustomerConflict
	}

	if attemptCustomerID.Valid &&
		attemptCustomerID.String != stripeCustomerID {
		return ErrCustomerConflict
	}

	// Check the current mapping while holding the user lock.
	var existingCustomerID string

	err = tx.QueryRowContext(
		ctx,
		`SELECT stripe_customer_id
		FROM billing_customers
		WHERE user_id = $1`,
		userID,
	).Scan(&existingCustomerID)

	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}

	if err == nil && existingCustomerID != stripeCustomerID {
		return fmt.Errorf(
			"existing mapping %q differs from %q: %w",
			existingCustomerID,
			stripeCustomerID,
			ErrCustomerConflict,
		)
	}

	// Insert the mapping or update its email only when the
	// existing Stripe customer ID matches.
	result, err := tx.ExecContext(
		ctx,
		`INSERT INTO billing_customers (
			user_id,
			email,
			stripe_customer_id,
			created_at,
			updated_at
		)
		VALUES($1, $2, $3, $4, $4)
		ON CONFLICT (user_id)
		DO UPDATE SET
			email = EXCLUDED.email,
			updated_at = EXCLUDED.updated_at
		WHERE billing_customers.stripe_customer_id =
			EXCLUDED.stripe_customer_id`,
		userID,
		email,
		stripeCustomerID,
		time.Now().UTC(),
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected != 1 {
		return fmt.Errorf(
			"billing mapping affected %d rows: %w",
			rowsAffected,
			ErrCustomerConflict,
		)
	}

	// Mark the attempt as created within the SAME transcation.
	result, err = tx.ExecContext(
		ctx,
		`UPDATE billing_customer_creation_attempts
		SET status = 'created',
			stripe_customer_id = $2,
			updated_at = NOW()
		WHERE user_id = $1
			AND status IN ('reconciliation_required', 'created')
			AND (
				stripe_customer_id IS NULL
				OR stripe_customer_id = $2
			)`,
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err = result.RowsAffected()
	if err != nil {
		return err
	}
	if rowsAffected != 1 {
		return fmt.Errorf(
			"creation attempt affected %d rows: %w",
			rowsAffected,
			ErrCustomerConflict,
		)
	}

	return tx.Commit()

}
