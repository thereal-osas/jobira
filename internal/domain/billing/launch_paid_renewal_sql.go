package billing

import (
	"context"
	"time"
)

type launchPaidRenewalRequest struct {
	UserID      uint
	PlanID      uint
	PeriodStart time.Time
	PeriodEnd   time.Time
	Evidence    launchPaidInvoiceEvidence
}

type launchPaidRenewalWriter interface {
	CompleteLaunchPaidRenewal(
		context.Context,
		launchPaidRenewalRequest,
	) error
}

var _ launchPaidRenewalWriter = (*SQLRepository)(nil)

func validateLaunchPaidRenewalRequest(
	request launchPaidRenewalRequest,
) error {
	evidence := request.Evidence

	expectedID, err := launchRenewalRequestID(
		evidence.InvoiceID,
	)

	if err != nil ||
		expectedID != evidence.RequestID ||
		request.UserID == 0 ||
		request.PlanID == 0 ||
		request.PeriodStart.IsZero() ||
		request.PeriodEnd.IsZero() ||
		!request.PeriodEnd.After(request.PeriodStart) ||
		!validLaunchStripeIdentifier(
			evidence.CustomerID, "cus_",
		) ||
		!validLaunchStripeIdentifier(
			evidence.SubscriptionID, "sub_",
		) ||
		!validLaunchStripeIdentifier(
			evidence.PriceID, "price_",
		) ||
		evidence.CouponID == "" {
		return ErrInvalidInput
	}

	return nil
}

func verifyLaunchPaidRenewalEvidence(
	stored launchStoredInvoiceAuthorization,
	evidence launchPaidInvoiceEvidence,
) error {
	if stored.AuthorizedAt.IsZero() ||
		stored.AuthorizedAt.Before(stored.DiscountStartsAt) ||
		!stored.AuthorizedAt.Before(stored.DiscountEndsAt) ||
		evidence.InvoiceCreatedAt.IsZero() ||
		evidence.InvoiceCreatedAt.Before(stored.DiscountStartsAt) ||
		!evidence.InvoiceCreatedAt.Before(stored.DiscountEndsAt) ||
		evidence.PaidAt.Before(
			stored.AuthorizedAt.Truncate(time.Second),
		) {
		return ErrWebhookInvalid
	}

	// Renewal invoices exist before their promotional
	// authorization is reserved. Preserve the original
	// authorization checks above, then reuse the shared
	// invoice evidence verifier.
	comparable := stored
	comparable.AuthorizedAt = evidence.InvoiceCreatedAt

	return verifyLaunchPaidInvoice(
		comparable,
		evidence,
	)
}

func (r *SQLRepository) CompleteLaunchPaidRenewal(
	ctx context.Context,
	request launchPaidRenewalRequest,
) error {
	if err := validateLaunchPaidRenewalRequest(
		request,
	); err != nil {
		return err
	}

	evidence := request.Evidence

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

	err = tx.QueryRowContext(ctx, `
        SELECT
            request_id,
            stripe_customer_id,
            stripe_subscription_id,
            stripe_invoice_id,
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
          AND stripe_invoice_id = $2
          AND user_id = $3
          AND plan_id = $4
          AND payment_kind = 'renewal'
        FOR UPDATE
    `,
		evidence.RequestID,
		evidence.InvoiceID,
		request.UserID,
		request.PlanID,
	).Scan(
		&stored.RequestID,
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

	if err != nil {
		return err
	}

	if err := verifyLaunchPaidRenewalEvidence(
		stored,
		evidence,
	); err != nil {
		return err
	}

	// Duplicate delivery must never reactivate an account.
	if stored.Status == "paid" {
		return tx.Commit()
	}

	var eligible bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM users u
            JOIN billing_customers bc
              ON bc.user_id = u.id
            JOIN subscription_plans sp
              ON sp.id = $2
             AND sp.role_type = u.role
             AND sp.plan_type = u.account_family
            WHERE u.id = $1
              AND u.account_status = 'active'
              AND bc.stripe_customer_id = $3
              AND sp.stripe_price_id = $4
              AND sp.billing_interval = 'monthly'
              AND sp.subscription_tier IN (
                  'standard', 'premium'
              )
              AND sp.is_active = true
        )
    `,
		request.UserID,
		request.PlanID,
		evidence.CustomerID,
		evidence.PriceID,
	).Scan(&eligible)

	if err != nil {
		return err
	}

	if !eligible {
		return ErrSubscriptionPriceMismatch
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE user_subscriptions
        SET status = 'active',
            current_period_start = $4,
            current_period_end = $5,
            updated_at = NOW()
        WHERE user_id = $1
          AND plan_id = $2
          AND stripe_subscription_id = $3
          AND status IN ('active', 'past_due')
          AND (
              cancel_at IS NULL
              OR cancel_at > NOW()
          )
          AND (
              current_period_end IS NULL
              OR current_period_end <= $5
          )
          AND (
              current_period_start IS NULL
              OR current_period_start <= $4
          )
          AND EXISTS (
              SELECT 1
              FROM billing_customers bc
              WHERE bc.user_id = $1
                AND bc.stripe_customer_id = $6
          )
    `,
		request.UserID,
		request.PlanID,
		evidence.SubscriptionID,
		request.PeriodStart.UTC(),
		request.PeriodEnd.UTC(),
		evidence.CustomerID,
	)

	if err := requireLaunchPaymentWrite(
		result, err,
	); err != nil {
		return err
	}

	result, err = tx.ExecContext(ctx, `
        UPDATE launch_payment_authorizations
        SET status = 'paid',
            updated_at = NOW()
        WHERE request_id = $1
          AND stripe_invoice_id = $2
          AND stripe_subscription_id = $3
          AND stripe_coupon_id = $4
          AND payment_kind = 'renewal'
          AND status = 'submitted'
    `,
		evidence.RequestID,
		evidence.InvoiceID,
		evidence.SubscriptionID,
		evidence.CouponID,
	)

	if err := requireLaunchPaymentWrite(
		result, err,
	); err != nil {
		return err
	}

	return tx.Commit()
}
