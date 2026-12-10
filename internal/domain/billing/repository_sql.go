package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) GetPlanByID(ctx context.Context, planID uint) (*BillingPlan, error) {
	query := `
		SELECT
			id,
			name,
			role_type,
			price_pence,
			COALESCE(stripe_price_id, '')
		FROM subscription_plans
		WHERE id = $1
		AND is_active = true
		LIMIT 1
	`

	var plan BillingPlan

	err := r.db.QueryRowContext(ctx, query, planID).Scan(
		&plan.ID,
		&plan.Name,
		&plan.RoleType,
		&plan.PricePence,
		&plan.StripePriceID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPlanNotFound
	}

	if err != nil {
		return nil, err
	}

	return &plan, nil
}

func (r *SQLRepository) GetUserEmail(ctx context.Context, userID uint) (string, error) {
	query := `
		SELECT email
		FROM users
		WHERE id = $1
		LIMIT 1
	`

	var email string

	err := r.db.QueryRowContext(ctx, query, userID).Scan(&email)
	if err != nil {
		return "", err
	}

	return email, nil
}

func (r *SQLRepository) GetOrCreateCustomerCreationAttempt(ctx context.Context, userID uint, idempotencyKey string) (*BillingCustomerCreationAttempt, error) {
	if userID == 0 || strings.TrimSpace(idempotencyKey) == "" {
		return nil, ErrInvalidInput
	}

	query := `
		INSERT INTO billing_customer_creation_attempts (
			user_id,
			idempotency_key,
			status
		)
			VALUES ($1, $2, 'pending')
			ON CONFLICT (user_id) DO NOTHING
	`

	if _, err := r.db.ExecContext(
		ctx,
		query,
		userID,
		idempotencyKey,
	); err != nil {
		return nil, err
	}

	var attempt BillingCustomerCreationAttempt
	var stripeCustomerID sql.NullString

	err := r.db.QueryRowContext(
		ctx,
		`
		SELECT
			id,
			user_id,
			idempotency_key,
			status,
			stripe_customer_id,
			created_at,
			updated_at
		FROM billing_customer_creation_attempts
		WHERE user_id = $1
		`,
		userID,
	).Scan(
		&attempt.ID,
		&attempt.UserID,
		&attempt.IdempotencyKey,
		&attempt.Status,
		&stripeCustomerID,
		&attempt.CreatedAt,
		&attempt.UpdatedAt,
	)
	if err != nil {
		return nil, err
	}

	if stripeCustomerID.Valid {
		attempt.StripeCustomerID = &stripeCustomerID.String
	}

	return &attempt, nil
}

func (r *SQLRepository) ClaimCustomerCreationAttempt(ctx context.Context, userID uint) (bool, error) {
	if userID == 0 {
		return false, ErrInvalidInput
	}

	result, err := r.db.ExecContext(
		ctx, `
		UPDATE billing_customer_creation_attempts
		SET
			status = 'creating',
			updated_at = NOW()
		WHERE user_id = $1
			AND status = 'pending'
			AND stripe_customer_id IS NULL
		`, userID)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	return rowsAffected == 1, nil
}

func (r *SQLRepository) MarkCustomerCreationAttemptCreated(ctx context.Context, userID uint, stripeCustomerID string) error {
	if userID == 0 || strings.TrimSpace(stripeCustomerID) == "" {
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(ctx, `
		UPDATE billing_customer_creation_attempts
		SET
			status = 'created',
			stripe_customer_id = $2,
			updated_at = NOW()
		WHERE user_id = $1
			AND status IN (
				'creating',
				'created',
				'reconciliation_required'
			)
			AND (
				stripe_customer_id IS NULL
				OR stripe_customer_id = $2
			)
	`, userID, stripeCustomerID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected != 1 {
		return ErrCustomerConflict
	}

	return nil
}

func (r *SQLRepository) MarkCustomerCreationAttemptForReconciliation(ctx context.Context, userID uint) error {
	if userID == 0 {
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(ctx, `
		UPDATE billing_customer_creation_attempts
		SET
			status = 'reconciliation_required',
			updated_at = NOW()
		WHERE user_id = $1
			AND status IN (
				'creating',
				'reconciliation_required'
			)
			AND stripe_customer_id IS NULL
	`, userID)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected != 1 {
		return ErrCustomerConflict
	}

	return nil
}
func (r *SQLRepository) GetStripeCustomerID(ctx context.Context, userID uint) (string, error) {
	query := `
		SELECT stripe_customer_id
		FROM billing_customers
		WHERE user_id = $1
		LIMIT 1
	`

	var stripeCustomerID string

	err := r.db.QueryRowContext(ctx, query, userID).Scan(&stripeCustomerID)

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrCustomerNotFound
	}

	if err != nil {
		return "", err
	}

	return stripeCustomerID, nil
}

func (r *SQLRepository) UpsertBillingCustomer(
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

	// Lock the account owner to coordinate with subscription
	// updates and other customer mapping operations.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Check whether this account already has a Stripe customer.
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

	// Never silently replace an existing Stripe customer.
	if err == nil && existingCustomerID != stripeCustomerID {
		return ErrCustomerConflict
	}

	// Allow initial creation or an idempotent update
	// using the same Stripe customer ID.
	query := `
		INSERT INTO billing_customers (
			user_id,
			email,
			stripe_customer_id,
			created_at,
			updated_at
		)
		VALUES ($1, $2, $3, $4, $4)
		ON CONFLICT (user_id)
		DO UPDATE SET
			email = EXCLUDED.email,
			updated_at = EXCLUDED.updated_at
		WHERE billing_customers.stripe_customer_id =
		      EXCLUDED.stripe_customer_id
	`

	result, err := tx.ExecContext(
		ctx,
		query,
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
		return ErrCustomerConflict
	}

	return tx.Commit()
}

func (r *SQLRepository) SaveCheckoutSession(ctx context.Context, record *CheckoutSessionRecord) error {
	if record == nil {
		return ErrInvalidInput
	}

	if record.PurchaseStripePriceID != "" {
		return r.saveCheckoutPurchaseEvidence(ctx, record)
	}

	query := `
	 	INSERT INTO billing_checkout_sessions (
			user_id,
			plan_id,
			stripe_session_id,
			stripe_customer_id,
			stripe_subscription_id,
			status,
			created_at,
			updated_at
		)

		VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
		RETURNING id, created_at, updated_at
	`

	now := time.Now()

	err := r.db.QueryRowContext(
		ctx,
		query,
		record.UserID,
		record.PlanID,
		record.StripeSessionID,
		record.StripeCustomerID,
		record.StripeSubscriptionID,
		record.Status,
		now,
	).Scan(
		&record.ID,
		&record.CreatedAt,
		&record.UpdatedAt,
	)

	return err

}

func (r *SQLRepository) MarkCheckoutSessionComplete(
	ctx context.Context,
	stripeSessionID string,
	stripeCustomerID string,
	stripeSubscriptionID string,
) (bool, error) {
	if strings.TrimSpace(stripeSessionID) == "" ||
		strings.TrimSpace(stripeCustomerID) == "" ||
		strings.TrimSpace(stripeSubscriptionID) == "" {
		return false, ErrInvalidInput
	}

	query := `
		UPDATE billing_checkout_sessions
		SET
			status = 'completed',
			stripe_customer_id = $1,
			stripe_subscription_id = $2,
			updated_at = $3
		WHERE stripe_session_id = $4
		  AND status <> 'completed'
		 AND (
        stripe_customer_id IS NULL
        OR stripe_customer_id = ''
        OR stripe_customer_id = $1
		)
		AND (
        	stripe_subscription_id IS NULL
        	OR stripe_subscription_id = ''
        	OR stripe_subscription_id = $2
		)
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		stripeCustomerID,
		stripeSubscriptionID,
		time.Now().UTC(),
		stripeSessionID,
	)
	if err != nil {
		return false, err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return false, err
	}

	if rowsAffected > 0 {
		return true, nil
	}

	var status string
	var storedCustomerID sql.NullString
	var storedSubscriptionID sql.NullString

	err = r.db.QueryRowContext(
		ctx,
		`
			SELECT
				status,
				stripe_customer_id,
				stripe_subscription_id
			FROM billing_checkout_sessions
			WHERE stripe_session_id = $1
		`,
		stripeSessionID,
	).Scan(
		&status,
		&storedCustomerID,
		&storedSubscriptionID,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return false, ErrCheckoutSessionNotFound
	}

	if err != nil {
		return false, err
	}

	if status != "completed" ||
		!storedCustomerID.Valid ||
		!storedSubscriptionID.Valid ||
		storedCustomerID.String != stripeCustomerID ||
		storedSubscriptionID.String != stripeSubscriptionID {
		return false, ErrInvalidInput
	}

	return false, nil
}

func (r *SQLRepository) GetCheckoutSessionByStripeSessionID(ctx context.Context, stripeSessionID string) (*CheckoutSessionRecord, error) {
	if strings.TrimSpace(stripeSessionID) == "" {
		return nil, ErrInvalidInput
	}

	query := `
		SELECT
			id,
			user_id,
			plan_id,
			stripe_session_id,
			COALESCE(stripe_customer_id, ''),
			COALESCE(stripe_subscription_id, ''),
			status,
			created_at,
			updated_at
		FROM billing_checkout_sessions
		WHERE stripe_session_id = $1
		LIMIT 1
	`

	var record CheckoutSessionRecord

	err := r.db.QueryRowContext(
		ctx,
		query,
		stripeSessionID,
	).Scan(
		&record.ID,
		&record.UserID,
		&record.PlanID,
		&record.StripeSessionID,
		&record.StripeCustomerID,
		&record.StripeSubscriptionID,
		&record.Status,
		&record.CreatedAt,
		&record.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCheckoutSessionNotFound
	}

	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (r *SQLRepository) GetCheckoutSessionBySubscriptionID(
	ctx context.Context,
	stripeSubscriptionID string,
) (*CheckoutSessionRecord, error) {
	query := `
		SELECT
			id,
			user_id,
			plan_id,
			stripe_session_id,
			stripe_customer_id,
			stripe_subscription_id,
			status,
			created_at,
			updated_at
		FROM billing_checkout_sessions
		WHERE stripe_subscription_id = $1
		ORDER BY id DESC
		LIMIT 1
	`

	var record CheckoutSessionRecord

	err := r.db.QueryRowContext(
		ctx,
		query,
		stripeSubscriptionID,
	).Scan(
		&record.ID,
		&record.UserID,
		&record.PlanID,
		&record.StripeSessionID,
		&record.StripeCustomerID,
		&record.StripeSubscriptionID,
		&record.Status,
		&record.CreatedAt,
		&record.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCheckoutSessionNotFound
	}

	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (r *SQLRepository) GetCheckoutSessionByCustomerID(
	ctx context.Context,
	stripeCustomerID string,
) (*CheckoutSessionRecord, error) {
	query := `
		SELECT
			id,
			user_id,
			plan_id,
			stripe_session_id,
			stripe_customer_id,
			stripe_subscription_id,
			status,
			created_at,
			updated_at
		FROM billing_checkout_sessions
		WHERE stripe_customer_id = $1
		  AND status <> 'expired'
		ORDER BY id DESC
		LIMIT 1
	`

	var record CheckoutSessionRecord

	err := r.db.QueryRowContext(
		ctx,
		query,
		stripeCustomerID,
	).Scan(
		&record.ID,
		&record.UserID,
		&record.PlanID,
		&record.StripeSessionID,
		&record.StripeCustomerID,
		&record.StripeSubscriptionID,
		&record.Status,
		&record.CreatedAt,
		&record.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrCheckoutSessionNotFound
	}

	if err != nil {
		return nil, err
	}

	return &record, nil
}

func (r *SQLRepository) MarkCheckoutSessionExpired(ctx context.Context, stripeSessionID string) error {
	query := `
		UPDATE billing_checkout_sessions
		SET
			status = 'expired',
			updated_at = $1
		WHERE stripe_session_id = $2
		  AND status <> 'completed'
		  AND status <> 'expired'
	`

	result, err := r.db.ExecContext(
		ctx,
		query,
		time.Now(),
		stripeSessionID,
	)
	if err != nil {
		return err
	}

	_, err = result.RowsAffected()
	if err != nil {
		return err
	}

	return nil
}

func (r *SQLRepository) ActivateUserSubscription(
	ctx context.Context,
	userID uint,
	planID uint,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	if userID == 0 ||
		planID == 0 ||
		strings.TrimSpace(stripeSubscriptionID) == "" ||
		periodStart.IsZero() ||
		periodEnd.IsZero() ||
		!periodEnd.After(periodStart) {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Serialize subscription activation with duo membership changes.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	now := time.Now().UTC()

	query := `
	INSERT INTO user_subscriptions (
		user_id,
		plan_id,
		status,
		stripe_subscription_id,
		current_period_start,
		current_period_end,
		created_at,
		updated_at
	)
	VALUES ($1, $2, 'active', $3, $4, $5, $6, $6)
	ON CONFLICT (user_id)
	DO UPDATE SET
		plan_id = CASE
		    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
		    THEN user_subscriptions.plan_id
		    ELSE EXCLUDED.plan_id
		END,
		status = CASE
		    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
		    THEN user_subscriptions.status
		    ELSE 'active'
		END,
		stripe_subscription_id = EXCLUDED.stripe_subscription_id,
		current_period_start = CASE
		    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
		    THEN user_subscriptions.current_period_start
		    ELSE EXCLUDED.current_period_start
		END,
		current_period_end = CASE
		    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
		    THEN user_subscriptions.current_period_end
		    ELSE EXCLUDED.current_period_end
		END,
		cancel_at = CASE
		    WHEN user_subscriptions.stripe_subscription_id IS DISTINCT FROM EXCLUDED.stripe_subscription_id
		    THEN NULL
		    ELSE user_subscriptions.cancel_at
		END,
		updated_at = EXCLUDED.updated_at
	WHERE
		(
			-- Same subscription: update only while it is active.
			(
				user_subscriptions.stripe_subscription_id =
					EXCLUDED.stripe_subscription_id
				AND user_subscriptions.status = 'active'
				AND (
					user_subscriptions.current_period_end IS NULL
					OR user_subscriptions.current_period_end <=
						EXCLUDED.current_period_end
				)
			)

			-- Different subscription: allow a new checkout
			-- only after the previous subscription has ended.
			OR (
				user_subscriptions.stripe_subscription_id
					IS DISTINCT FROM EXCLUDED.stripe_subscription_id
				AND user_subscriptions.status IN (
					'cancelled',
					'canceled',
					'expired'
				)
				AND (
					user_subscriptions.current_period_start IS NULL
					OR user_subscriptions.current_period_start <=
						EXCLUDED.current_period_start
				)
                                AND EXISTS (
                                    SELECT 1
                                    FROM billing_checkout_sessions incoming
                                    JOIN billing_checkout_sessions existing
                                      ON existing.user_id = incoming.user_id
                                    WHERE incoming.user_id = EXCLUDED.user_id
                                      AND incoming.plan_id = EXCLUDED.plan_id
                                      AND incoming.stripe_subscription_id = EXCLUDED.stripe_subscription_id
                                      AND incoming.status = 'completed'
                                      AND existing.stripe_subscription_id = user_subscriptions.stripe_subscription_id
                                      AND existing.status = 'completed'
                                      AND incoming.id > existing.id
                                )
			)

			-- Preserve first-time activation for rows
			-- that do not yet have a Stripe subscription ID.
			OR (
				user_subscriptions.stripe_subscription_id IS NULL
				AND user_subscriptions.status NOT IN (
					'cancelled',
					'canceled',
					'expired'
				)
			)
		)
`

	result, err := tx.ExecContext(
		ctx,
		query,
		userID,
		planID,
		stripeSubscriptionID,
		periodStart.UTC(),
		periodEnd.UTC(),
		now,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrSubscriptionNotFound
	}

	if err := tx.Commit(); err != nil {
		return err
	}

	return nil
}

func (r *SQLRepository) ReplaceUserSubscriptionFromCheckout(
	ctx context.Context,
	userID uint,
	planID uint,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	if userID == 0 ||
		planID == 0 ||
		strings.TrimSpace(stripeSubscriptionID) == "" ||
		periodStart.IsZero() ||
		periodEnd.IsZero() ||
		!periodEnd.After(periodStart) {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	//Lock the subscription owner before replacing their plan.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	if err := replaceCheckoutSubscriptionTx(
		ctx, tx, userID, planID,
		stripeSubscriptionID,
		periodStart, periodEnd,
	); err != nil {
		return err
	}

	return tx.Commit()
}

func replaceCheckoutSubscriptionTx(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
	planID uint,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	now := time.Now().UTC()

	query := `
		INSERT INTO user_subscriptions (
			user_id,
			plan_id,
			status,
			stripe_subscription_id,
			current_period_start,
			current_period_end,
			created_at,
			updated_at
		)
		VALUES ($1, $2, 'active', $3, $4, $5, $6, $6)
		ON CONFLICT (user_id)
		DO UPDATE SET
			plan_id = CASE
			    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
			    THEN user_subscriptions.plan_id
			    ELSE EXCLUDED.plan_id
			END,
			status = CASE
			    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
			    THEN user_subscriptions.status
			    ELSE 'active'
			END,
			stripe_subscription_id = EXCLUDED.stripe_subscription_id,
			current_period_start = CASE
			    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
			    THEN user_subscriptions.current_period_start
			    ELSE EXCLUDED.current_period_start
			END,
			current_period_end = CASE
			    WHEN user_subscriptions.stripe_subscription_id = EXCLUDED.stripe_subscription_id
			    THEN user_subscriptions.current_period_end
			    ELSE EXCLUDED.current_period_end
			END,
			cancel_at = CASE
                    WHEN user_subscriptions.stripe_subscription_id
                         IS DISTINCT FROM EXCLUDED.stripe_subscription_id
                    THEN NULL
                    ELSE user_subscriptions.cancel_at
                END,
                updated_at = EXCLUDED.updated_at
            WHERE
                (
                    user_subscriptions.stripe_subscription_id =
                        EXCLUDED.stripe_subscription_id
                    AND (
                        user_subscriptions.current_period_end IS NULL
                        OR user_subscriptions.current_period_end <=
                            EXCLUDED.current_period_end
                    )
                    AND (
                        user_subscriptions.current_period_start IS NULL
                        OR user_subscriptions.current_period_start <=
                            EXCLUDED.current_period_start
                    )
                )
                OR (
                    NULLIF(
                        user_subscriptions.stripe_subscription_id, ''
                    ) IS NULL
                )
                OR (
                    user_subscriptions.stripe_subscription_id
                        IS DISTINCT FROM EXCLUDED.stripe_subscription_id
                    AND EXISTS (
                        SELECT 1
                        FROM billing_checkout_sessions incoming
                        JOIN billing_checkout_sessions existing
                          ON existing.user_id = incoming.user_id
                        WHERE incoming.user_id = EXCLUDED.user_id
                          AND incoming.plan_id = EXCLUDED.plan_id
                          AND incoming.stripe_subscription_id =
                              EXCLUDED.stripe_subscription_id
                          AND incoming.status = 'completed'
                          AND existing.stripe_subscription_id =
                              user_subscriptions.stripe_subscription_id
                          AND existing.status = 'completed'
                          AND incoming.id > existing.id
                    )
                )
        `

	result, err := tx.ExecContext(
		ctx,
		query,
		userID,
		planID,
		stripeSubscriptionID,
		periodStart,
		periodEnd,
		now,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrStaleSubscriptionPeriod
	}

	return nil
}

func (r *SQLRepository) UpdateUserSubscriptionStatusByCustomer(
	ctx context.Context,
	stripeCustomerID string,
	status string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer to its Jobira user.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		// Preserve existing zero-row update behaviour.
		return tx.Commit()
	}
	if err != nil {
		return err
	}

	// Coordinate with Duo membership and subscription changes.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Update only if the customer mapping still belongs to this user.
	query := `
		UPDATE user_subscriptions
		SET
			status = $1,
			updated_at = $2
		WHERE user_id = $3
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $4
			  AND user_id = $3
		  )
	`

	_, err = tx.ExecContext(
		ctx,
		query,
		status,
		time.Now(),
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdateUserSubscriptionRenewalByCustomer(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer to its Jobira user.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner to coordinate with Duo seat changes.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Revalidate the customer mapping during the update.
	query := `
		UPDATE user_subscriptions
		SET
			status = 'active',
			stripe_subscription_id = $1,
			current_period_start = $2,
			current_period_end = $3,
			updated_at = $4
		WHERE user_id = $5
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $6
			  AND user_id = $5
		  )
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		stripeSubscriptionID,
		periodStart,
		periodEnd,
		time.Now(),
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrSubscriptionNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdateUserSubscriptionStatusByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer to its Jobira user.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id
		 FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner before changing subscription status.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Preserve subscription-ID matching and customer validation.
	query := `
		UPDATE user_subscriptions
		SET
			status = $1,
			cancel_at = CASE
                            WHEN $1 IN ('cancelled', 'canceled')
                            THEN NULL
                            ELSE cancel_at
                        END,
			updated_at = $2
		WHERE stripe_subscription_id = $3
		  AND user_id = $4
                  AND (
                        status NOT IN ('cancelled', 'canceled', 'incomplete_expired')
                        OR status = $1
                        OR (
                            status IN ('cancelled', 'canceled')
                            AND $1 IN ('cancelled', 'canceled')
                        )
                  )
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $5
			  AND user_id = $4
		  )
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		status,
		time.Now().UTC(),
		stripeSubscriptionID,
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrSubscriptionNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdateUserSubscriptionCancellationByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
	cancelAt *time.Time,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer to the Jobira account owner.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id
		 FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner to coordinate subscription and Duo seat changes.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Update only the subscription matching this Stripe customer.
	query := `
		UPDATE user_subscriptions
		SET
			status = $1,
			cancel_at = $2,
			updated_at = $3
		WHERE stripe_subscription_id = $4
		  AND user_id = $5
                  AND (
                        status NOT IN ('cancelled', 'canceled', 'incomplete_expired')
                        OR status = $1
                        OR (
                            status IN ('cancelled', 'canceled')
                            AND $1 IN ('cancelled', 'canceled')
                        )
                  )
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $6
			  AND user_id = $5
		  )
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		status,
		cancelAt,
		time.Now().UTC(),
		stripeSubscriptionID,
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrSubscriptionNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) UpdateUserSubscriptionRenewalByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {

	if strings.TrimSpace(stripeCustomerID) == "" ||
		strings.TrimSpace(stripeSubscriptionID) == "" ||
		periodStart.IsZero() ||
		periodEnd.IsZero() ||
		!periodEnd.After(periodStart) {
		return ErrInvalidInput
	}

	periodStart = periodStart.UTC()
	periodEnd = periodEnd.UTC()

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id
		 FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Lock the subscription owner.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Preserve existing Stripe subscription and period safeguards.
	query := `
		UPDATE user_subscriptions
		SET
			status = 'active',
			current_period_start = $1,
			current_period_end = $2,
			updated_at = $3
		WHERE stripe_subscription_id = $4
		  AND status IN ('active', 'past_due', 'trialing')
		  AND user_id = $5
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $6
			  AND user_id = $5
		  )
		  AND (
			current_period_end IS NULL
			OR current_period_end <= $2
                  )
                  AND (
                        current_period_start IS NULL
                        OR current_period_start <= $1
                  )
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		periodStart,
		periodEnd,
		time.Now().UTC(),
		stripeSubscriptionID,
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		var currentPeriodEnd sql.NullTime
		var currentPeriodStart sql.NullTime

		err = tx.QueryRowContext(
			ctx,
			`SELECT current_period_start, current_period_end
                         FROM user_subscriptions
			 WHERE stripe_subscription_id = $1
			   AND user_id = $2
			   AND EXISTS (
				 SELECT 1
				 FROM billing_customers
				 WHERE stripe_customer_id = $3
				   AND user_id = $2
			   )`,
			stripeSubscriptionID,
			userID,
			stripeCustomerID,
		).Scan(&currentPeriodStart, &currentPeriodEnd)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrSubscriptionNotFound
		}
		if err != nil {
			return err
		}

		if (currentPeriodEnd.Valid &&
			currentPeriodEnd.Time.After(periodEnd)) ||
			(currentPeriodStart.Valid &&
				currentPeriodStart.Time.After(periodStart)) {
			return ErrStaleSubscriptionPeriod
		}

		return ErrSubscriptionNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) GetPromoCode(ctx context.Context, code string) (*PromoCode, error) {
	query := `
		SELECT
			id,
			code,
			COALESCE(description, ''),
			discount_type,
			percentage_off,
			fixed_amount_pence,
			free_months,
			max_uses,
			times_used,
			COALESCE(user_type, ''),
			plan_id,
			starts_at,
			expires_at,
			is_active,
			created_at,
			updated_at
		FROM promo_codes
		WHERE code = $1
		LIMIT 1
	`

	var promo PromoCode
	var planID sql.NullInt64
	var startsAt sql.NullTime
	var expiresAt sql.NullTime

	err := r.db.QueryRowContext(ctx, query, code).Scan(
		&promo.ID,
		&promo.Code,
		&promo.Description,
		&promo.DiscountType,
		&promo.PercentageOff,
		&promo.FixedAmountPence,
		&promo.FreeMonths,
		&promo.MaxUses,
		&promo.TimesUsed,
		&promo.UserType,
		&planID,
		&startsAt,
		&expiresAt,
		&promo.IsActive,
		&promo.CreatedAt,
		&promo.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPromoCodeNotFound
	}

	if err != nil {
		return nil, err
	}

	if planID.Valid {
		value := uint(planID.Int64)
		promo.PlanID = &value
	}

	if startsAt.Valid {
		promo.StartsAt = &startsAt.Time
	}

	if expiresAt.Valid {
		promo.ExpiresAt = &expiresAt.Time
	}

	return &promo, nil
}

func (r *SQLRepository) IncrementPromoUse(ctx context.Context, code string) error {
	query := `
		UPDATE promo_codes
		SET
			times_used = times_used + 1,
			updated_at = $1
		WHERE code = $2
	`

	_, err := r.db.ExecContext(ctx, query, time.Now(), code)
	return err
}

func (r *SQLRepository) GetPlanByStripePriceID(ctx context.Context, stripePriceID string) (*BillingPlan, error) {
	query := `
		SELECT
			id,
			name,
			role_type,
			price_pence,
			COALESCE(stripe_price_id, '')
		FROM subscription_plans
		WHERE stripe_price_id = $1
		  AND is_active = true
		LIMIT 1
	`

	var plan BillingPlan

	err := r.db.QueryRowContext(
		ctx,
		query,
		stripePriceID,
	).Scan(
		&plan.ID,
		&plan.Name,
		&plan.RoleType,
		&plan.PricePence,
		&plan.StripePriceID,
	)

	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrPlanNotFound
		}
		return nil, err
	}

	return &plan, nil
}

func (r *SQLRepository) UpdateUserSubscriptionPlanByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	planID uint,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer to its Jobira user.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id
		 FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Lock the owner to coordinate with Duo seat changes.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	// Preserve Stripe subscription matching and customer validation.
	query := `
		UPDATE user_subscriptions
		SET
			plan_id = $1,
			updated_at = $2
		WHERE stripe_subscription_id = $3
		  AND user_id = $4
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $5
			  AND user_id = $4
		  )
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		planID,
		time.Now().UTC(),
		stripeSubscriptionID,
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		return ErrSubscriptionNotFound
	}

	return tx.Commit()
}

func (r *SQLRepository) ReconcileUserSubscriptionByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
	cancelAt *time.Time,
	planID uint,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	// Resolve the Stripe customer to its Jobira account owner.
	var userID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT user_id
		 FROM billing_customers
		 WHERE stripe_customer_id = $1
		 LIMIT 1`,
		stripeCustomerID,
	).Scan(&userID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Serialize reconciliation with other subscription writers
	// and Duo membership changes.
	var lockedUserID uint

	err = tx.QueryRowContext(
		ctx,
		`SELECT id FROM users WHERE id = $1 FOR UPDATE`,
		userID,
	).Scan(&lockedUserID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrSubscriptionNotFound
	}
	if err != nil {
		return err
	}

	// Preserve Stripe identity matching and active-plan validation.
	if err := ensureSubscriptionFamilyChange(
		ctx,
		tx,
		userID,
		stripeSubscriptionID,
		planID,
	); err != nil {
		return err
	}

	query := `
		UPDATE user_subscriptions
		SET
			status = $1,
			cancel_at = $2,
			plan_id = $3,
			updated_at = $4
		WHERE stripe_subscription_id = $5
		  AND user_id = $6
                  AND (
                        status NOT IN ('cancelled', 'canceled', 'incomplete_expired')
                        OR status = $1
                        OR (
                            status IN ('cancelled', 'canceled')
                            AND $1 IN ('cancelled', 'canceled')
                        )
                  )
		  AND EXISTS (
			SELECT 1
			FROM billing_customers
			WHERE stripe_customer_id = $7
			  AND user_id = $6
		  )
		  AND EXISTS (
			SELECT 1
			FROM subscription_plans
			WHERE id = $3
			  AND is_active = true
		  )
	`

	result, err := tx.ExecContext(
		ctx,
		query,
		status,
		cancelAt,
		planID,
		time.Now().UTC(),
		stripeSubscriptionID,
		userID,
		stripeCustomerID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected != 1 {
		return ErrSubscriptionNotFound
	}

	return tx.Commit()
}

