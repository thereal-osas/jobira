package billing

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
)

type launchRenewalReservation struct {
	launchPaymentReservation
	InvoiceID      string
	SubscriptionID string
	CouponID       string
	Status         string
}

type launchRenewalPaymentRepository interface {
	ReserveLaunchRenewal(
		context.Context,
		string,
		string,
		string,
		time.Time,
		launchRenewalAuthorization,
	) (*launchRenewalReservation, error)

	BindLaunchRenewalCoupon(
		context.Context,
		string,
		string,
		string,
	) error

	MarkLaunchRenewalSubmitted(
		context.Context,
		string,
		string,
		string,
	) error
}

var _ launchRenewalPaymentRepository = (*SQLRepository)(nil)

var launchRenewalRequestPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{1,200}$`)

func validateLaunchRenewalReservation(
	requestID string,
	invoiceID string,
	productID string,
	invoiceAt time.Time,
	now time.Time,
	authorization launchRenewalAuthorization,
) error {
	money := authorization.Decision.Authorization

	if !launchRenewalRequestPattern.MatchString(requestID) ||
		!validLaunchStripeIdentifier(invoiceID, "in_") ||
		!validLaunchStripeIdentifier(productID, "prod_") ||
		!validLaunchStripeIdentifier(authorization.CustomerID, "cus_") ||
		!validLaunchStripeIdentifier(authorization.SubscriptionID, "sub_") ||
		!validLaunchStripeIdentifier(authorization.PriceID, "price_") ||
		authorization.UserID == 0 ||
		authorization.PlanID == 0 ||
		!authorization.Decision.DiscountRequired ||
		invoiceAt.IsZero() ||
		now.IsZero() ||
		invoiceAt.After(now) ||
		money.DiscountEndsAt == nil ||
		!invoiceAt.Before(*money.DiscountEndsAt) ||
		!now.Before(*money.DiscountEndsAt) {
		return ErrInvalidInput
	}

	_, err := buildLaunchStripeCoupon(
		money,
		productID,
		requestID,
		now,
	)

	return err
}

func (r *SQLRepository) ReserveLaunchRenewal(
	ctx context.Context,
	requestID string,
	invoiceID string,
	productID string,
	invoiceAt time.Time,
	authorization launchRenewalAuthorization,
) (*launchRenewalReservation, error) {
	if err := validateLaunchRenewalReservation(
		requestID,
		invoiceID,
		productID,
		invoiceAt,
		time.Now().UTC(),
		authorization,
	); err != nil {
		return nil, err
	}

	money := authorization.Decision.Authorization

	const query = `
        WITH settings AS (
            SELECT
                launch_grace_enabled,
                launch_grace_started_at
            FROM platform_access_settings
            ORDER BY id DESC
            LIMIT 1
        ),
        promotion_window AS (
            SELECT
                launch_grace_enabled,
                (
                    date_trunc('month', launch_grace_started_at)
                    + INTERVAL '2 months'
                    + (
                        launch_grace_started_at
                        - date_trunc('month', launch_grace_started_at)
                    )
                ) AT TIME ZONE 'UTC' AS starts_at,
                (
                    date_trunc('month', launch_grace_started_at)
                    + INTERVAL '4 months'
                    + (
                        launch_grace_started_at
                        - date_trunc('month', launch_grace_started_at)
                    )
                ) AT TIME ZONE 'UTC' AS ends_at
            FROM settings
        )
        INSERT INTO launch_payment_authorizations (
            request_id,
            user_id,
            plan_id,
            payment_kind,
            stripe_customer_id,
            stripe_subscription_id,
            stripe_invoice_id,
            stripe_price_id,
            stripe_product_id,
            base_amount_pence,
            discount_amount_pence,
            payable_amount_pence,
            authorized_at,
            discount_starts_at,
            discount_ends_at
        )
        SELECT
            $1, u.id, sp.id, 'renewal',
            $4, $5, $6, $7, $8,
            $9::bigint, $10::bigint, $11::bigint,
            NOW(), w.starts_at, w.ends_at
        FROM users u
        JOIN user_subscriptions us
          ON us.user_id = u.id
         AND us.plan_id = $3
         AND us.stripe_subscription_id = $5
        JOIN subscription_plans sp
          ON sp.id = us.plan_id
         AND sp.role_type = u.role
         AND sp.plan_type = u.account_family
        JOIN billing_customers bc
          ON bc.user_id = u.id
         AND bc.stripe_customer_id = $4
        CROSS JOIN promotion_window w
        WHERE u.id = $2
          AND u.account_status = 'active'
          AND us.status IN ('active', 'past_due')
          AND (
              us.cancel_at IS NULL
              OR us.cancel_at > NOW()
          )
          AND sp.is_active = true
          AND sp.billing_interval = 'monthly'
          AND sp.subscription_tier IN ('standard', 'premium')
          AND sp.stripe_price_id = $7
          AND sp.price_pence::bigint = $9::bigint
          AND w.launch_grace_enabled = true
          AND NOW() >= w.starts_at
          AND NOW() < w.ends_at
          AND $12 >= w.starts_at
          AND $12 < w.ends_at
          AND $12 <= NOW()
          AND w.ends_at = $13
        ON CONFLICT (stripe_invoice_id) DO NOTHING
        RETURNING
            authorized_at,
            discount_starts_at,
            discount_ends_at
    `

	result := &launchRenewalReservation{
		launchPaymentReservation: launchPaymentReservation{
			RequestID:           requestID,
			UserID:              authorization.UserID,
			PlanID:              authorization.PlanID,
			CustomerID:          authorization.CustomerID,
			PriceID:             authorization.PriceID,
			ProductID:           productID,
			BaseAmountPence:     money.BaseAmountPence,
			DiscountAmountPence: money.DiscountAmountPence,
			PayableAmountPence:  money.PayableAmountPence,
		},
		InvoiceID:      invoiceID,
		SubscriptionID: authorization.SubscriptionID,
		Status:         "reserved",
	}

	err := r.db.QueryRowContext(
		ctx,
		query,
		requestID,
		authorization.UserID,
		authorization.PlanID,
		authorization.CustomerID,
		authorization.SubscriptionID,
		invoiceID,
		authorization.PriceID,
		productID,
		money.BaseAmountPence,
		money.DiscountAmountPence,
		money.PayableAmountPence,
		invoiceAt.UTC(),
		*money.DiscountEndsAt,
	).Scan(
		&result.AuthorizedAt,
		&result.DiscountStartsAt,
		&result.DiscountEndsAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		existing, recoveryErr := r.GetLaunchRenewalReservation(
			ctx, invoiceID,
		)
		if recoveryErr != nil {
			return nil, recoveryErr
		}

		if err := verifyLaunchRenewalRecoveryBinding(
			existing,
			requestID,
			invoiceID,
			productID,
			authorization,
		); err != nil {
			return nil, err
		}

		return existing, nil
	}

	if err != nil {
		return nil, err
	}

	return result, nil
}

func (r *SQLRepository) BindLaunchRenewalCoupon(
	ctx context.Context,
	requestID string,
	invoiceID string,
	couponID string,
) error {
	if !launchRenewalRequestPattern.MatchString(requestID) ||
		!validLaunchStripeIdentifier(invoiceID, "in_") ||
		couponID == "" {
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(ctx, `
        UPDATE launch_payment_authorizations
        SET stripe_coupon_id = $3,
            status = 'coupon_created',
            updated_at = NOW()
        WHERE request_id = $1
          AND stripe_invoice_id = $2
          AND payment_kind = 'renewal'
          AND NOW() < discount_ends_at
          AND (
              (
                  status = 'reserved'
                  AND stripe_coupon_id IS NULL
              )
              OR (
                  status = 'coupon_created'
                  AND stripe_coupon_id = $3
              )
          )
    `, requestID, invoiceID, couponID)

	return requireLaunchPaymentWrite(result, err)
}

func (r *SQLRepository) MarkLaunchRenewalSubmitted(
	ctx context.Context,
	requestID string,
	invoiceID string,
	couponID string,
) error {
	if !launchRenewalRequestPattern.MatchString(requestID) ||
		!validLaunchStripeIdentifier(invoiceID, "in_") ||
		couponID == "" {
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(ctx, `
        UPDATE launch_payment_authorizations
        SET status = 'submitted',
            updated_at = NOW()
        WHERE request_id = $1
          AND stripe_invoice_id = $2
          AND stripe_coupon_id = $3
          AND payment_kind = 'renewal'
          AND status IN ('coupon_created', 'submitted')
          AND NOW() < discount_ends_at
    `, requestID, invoiceID, couponID)

	return requireLaunchPaymentWrite(result, err)
}
