package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type launchPaidCheckoutRequest struct {
	SessionID   string
	UserID      uint
	PlanID      uint
	PeriodStart time.Time
	PeriodEnd   time.Time
	Evidence    launchPaidInvoiceEvidence
}

func validateLaunchPaidCheckoutRequest(
	request launchPaidCheckoutRequest,
) error {
	if !validLaunchStripeIdentifier(
		request.SessionID, "cs_",
	) ||
		request.UserID == 0 ||
		request.PlanID == 0 ||
		request.PeriodStart.IsZero() ||
		request.PeriodEnd.IsZero() ||
		!request.PeriodEnd.After(request.PeriodStart) ||
		request.Evidence.RequestID == "" {
		return ErrWebhookInvalid
	}

	return nil
}

type launchPaidCheckoutWriter interface {
	CompleteLaunchPaidCheckout(
		context.Context,
		launchPaidCheckoutRequest,
	) error
}

var _ launchPaidCheckoutWriter = (*SQLRepository)(nil)

func (r *SQLRepository) CompleteLaunchPaidCheckout(
	ctx context.Context,
	request launchPaidCheckoutRequest,
) error {
	if err := validateLaunchPaidCheckoutRequest(
		request,
	); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var lockedUserID uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, request.UserID).Scan(&lockedUserID)

	if err != nil {
		return err
	}

	var stored launchStoredInvoiceAuthorization
	var storedSessionID string
	var storedUserID uint
	var storedPlanID uint

	err = tx.QueryRowContext(ctx, `
        SELECT
            request_id,
            user_id,
            plan_id,
            stripe_session_id,
            stripe_customer_id,
            COALESCE(stripe_subscription_id, ''),
            COALESCE(stripe_invoice_id, ''),
            stripe_price_id,
            COALESCE(stripe_coupon_id, ''),
            base_amount_pence,
            discount_amount_pence,
            payable_amount_pence,
            authorized_at,
            discount_starts_at,
            discount_ends_at,
            status
        FROM launch_payment_authorizations
        WHERE request_id = $1
          AND payment_kind = 'checkout'
          AND stripe_session_id = $2
          AND user_id = $3
          AND plan_id = $4
        FOR UPDATE
    `,
		request.Evidence.RequestID,
		request.SessionID,
		request.UserID,
		request.PlanID,
	).Scan(
		&stored.RequestID,
		&storedUserID,
		&storedPlanID,
		&storedSessionID,
		&stored.CustomerID,
		&stored.SubscriptionID,
		&stored.InvoiceID,
		&stored.PriceID,
		&stored.CouponID,
		&stored.BaseAmountPence,
		&stored.DiscountAmountPence,
		&stored.PayableAmountPence,
		&stored.AuthorizedAt,
		&stored.DiscountStartsAt,
		&stored.DiscountEndsAt,
		&stored.Status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrWebhookInvalid
	}
	if err != nil {
		return err
	}

	if storedUserID != request.UserID ||
		storedPlanID != request.PlanID ||
		storedSessionID != request.SessionID {
		return ErrWebhookInvalid
	}

	if err := verifyLaunchPaidInvoice(
		stored,
		request.Evidence,
	); err != nil {
		return err
	}

	if stored.Status == "paid" {
		// Exact verified replay. Never reactivate an old subscription.
		return nil
	}

	var validOwner bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM billing_customers bc
            JOIN users u
              ON u.id = bc.user_id
            JOIN subscription_plans sp
              ON sp.id = $3
            WHERE bc.user_id = $1
              AND bc.stripe_customer_id = $2
              AND u.account_status = 'active'
              AND u.account_family = sp.plan_type
              AND u.role = sp.role_type
              AND sp.stripe_price_id = $4
              AND sp.billing_interval = 'monthly'
              AND sp.subscription_tier IN (
                  'standard', 'premium'
              )
        )
    `,
		request.UserID,
		stored.CustomerID,
		request.PlanID,
		stored.PriceID,
	).Scan(&validOwner)

	if err != nil {
		return err
	}

	if !validOwner {
		return ErrWebhookInvalid
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE billing_checkout_sessions
        SET status = 'completed',
            stripe_subscription_id = $1,
            updated_at = NOW()
        WHERE stripe_session_id = $2
          AND user_id = $3
          AND plan_id = $4
          AND stripe_customer_id = $5
          AND purchase_stripe_price_id = $6
          AND status = 'created'
          AND (
              stripe_subscription_id IS NULL
              OR stripe_subscription_id = ''
              OR stripe_subscription_id = $1
          )
    `,
		request.Evidence.SubscriptionID,
		request.SessionID,
		request.UserID,
		request.PlanID,
		stored.CustomerID,
		stored.PriceID,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrWebhookInvalid
	}

	if err := replaceCheckoutSubscriptionTx(
		ctx,
		tx,
		request.UserID,
		request.PlanID,
		request.Evidence.SubscriptionID,
		request.PeriodStart.UTC(),
		request.PeriodEnd.UTC(),
	); err != nil {
		return err
	}

	result, err = tx.ExecContext(ctx, `
        UPDATE launch_payment_authorizations
        SET stripe_subscription_id = $1,
            stripe_invoice_id = $2,
            status = 'paid',
            updated_at = NOW()
        WHERE request_id = $3
          AND status = 'submitted'
    `,
		request.Evidence.SubscriptionID,
		request.Evidence.InvoiceID,
		stored.RequestID,
	)

	if err != nil {
		return err
	}

	affected, err = result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrWebhookInvalid
	}

	return tx.Commit()
}
