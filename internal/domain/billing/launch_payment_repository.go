package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type launchPaymentReservation struct {
	RequestID           string
	UserID              uint
	PlanID              uint
	CustomerID          string
	PriceID             string
	ProductID           string
	BaseAmountPence     int64
	DiscountAmountPence int64
	PayableAmountPence  int64
	AuthorizedAt        time.Time
	DiscountStartsAt    time.Time
	DiscountEndsAt      time.Time
}

type launchPaymentRepository interface {
	ReserveLaunchCheckout(
		context.Context,
		string,
		uint,
		uint,
		string,
		string,
		string,
		launchInvoiceAuthorization,
	) (*launchPaymentReservation, error)

	BindLaunchCheckoutCoupon(
		context.Context,
		string,
		string,
	) error

	SaveLaunchCheckoutSubmission(
		context.Context,
		string,
		string,
		*CheckoutSessionRecord,
	) error
}

var _ launchPaymentRepository = (*SQLRepository)(nil)

func (r *SQLRepository) ReserveLaunchCheckout(
	ctx context.Context,
	requestID string,
	userID uint,
	planID uint,
	customerID string,
	priceID string,
	productID string,
	authorization launchInvoiceAuthorization,
) (*launchPaymentReservation, error) {
	if userID == 0 ||
		planID == 0 ||
		authorization.DiscountEndsAt == nil ||
		authorization.DiscountAmountPence <= 0 {
		return nil, ErrInvalidInput
	}

	if _, err := buildLaunchStripeCoupon(
		authorization,
		productID,
		requestID,
		time.Now().UTC(),
	); err != nil {
		return nil, err
	}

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
            $1, u.id, sp.id, 'checkout',
            $4, $5, $6, $7, $8, $9,
            NOW(), w.starts_at, w.ends_at
        FROM users u
        JOIN subscription_plans sp
          ON sp.id = $3
         AND sp.role_type = u.role
         AND sp.plan_type = u.account_family
         AND sp.is_active = true
         AND sp.billing_interval = 'monthly'
         AND sp.subscription_tier IN ('standard', 'premium')
         AND sp.stripe_price_id = $5
         AND sp.price_pence = $7
        JOIN billing_customers bc
          ON bc.user_id = u.id
         AND bc.stripe_customer_id = $4
        CROSS JOIN promotion_window w
        WHERE u.id = $2
          AND u.account_status = 'active'
          AND w.launch_grace_enabled = true
          AND NOW() >= w.starts_at
          AND NOW() + INTERVAL '35 minutes' < w.ends_at
          AND w.ends_at = $10
        RETURNING
            authorized_at,
            discount_starts_at,
            discount_ends_at
    `

	result := &launchPaymentReservation{
		RequestID:           requestID,
		UserID:              userID,
		PlanID:              planID,
		CustomerID:          customerID,
		PriceID:             priceID,
		ProductID:           productID,
		BaseAmountPence:     authorization.BaseAmountPence,
		DiscountAmountPence: authorization.DiscountAmountPence,
		PayableAmountPence:  authorization.PayableAmountPence,
	}

	err := r.db.QueryRowContext(
		ctx,
		query,
		requestID,
		userID,
		planID,
		customerID,
		priceID,
		productID,
		authorization.BaseAmountPence,
		authorization.DiscountAmountPence,
		authorization.PayableAmountPence,
		*authorization.DiscountEndsAt,
	).Scan(
		&result.AuthorizedAt,
		&result.DiscountStartsAt,
		&result.DiscountEndsAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLaunchDiscountNotReady
	}

	if err != nil {
		return nil, err
	}

	return result, nil
}

func requireLaunchPaymentWrite(
	result sql.Result,
	err error,
) error {
	if err != nil {
		return err
	}

	if result == nil {
		return ErrInvalidInput
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrLaunchDiscountNotReady
	}

	return nil
}

func (r *SQLRepository) BindLaunchCheckoutCoupon(
	ctx context.Context,
	requestID string,
	couponID string,
) error {
	if requestID == "" || couponID == "" {
		return ErrInvalidInput
	}

	result, err := r.db.ExecContext(ctx, `
        UPDATE launch_payment_authorizations
        SET stripe_coupon_id = $2,
            status = 'coupon_created',
            updated_at = NOW()
        WHERE request_id = $1
          AND payment_kind = 'checkout'
          AND NOW() < discount_ends_at
          AND (
              (
                  status = 'reserved'
                  AND stripe_coupon_id IS NULL
              )
              OR (
                  status = 'coupon_created'
                  AND stripe_coupon_id = $2
              )
          )
    `, requestID, couponID)

	return requireLaunchPaymentWrite(result, err)
}

func validLaunchCheckoutSubmission(
	requestID string,
	couponID string,
	record *CheckoutSessionRecord,
) bool {
	return requestID != "" &&
		couponID != "" &&
		record != nil &&
		record.UserID != 0 &&
		record.PlanID != 0 &&
		record.StripeSessionID != "" &&
		record.StripeCustomerID != "" &&
		record.StripeSubscriptionID == "" &&
		record.Status == "created" &&
		validCheckoutPurchasePrice(record.PurchaseStripePriceID)
}

func (r *SQLRepository) SaveLaunchCheckoutSubmission(
	ctx context.Context,
	requestID string,
	couponID string,
	record *CheckoutSessionRecord,
) error {
	if !validLaunchCheckoutSubmission(
		requestID,
		couponID,
		record,
	) {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	result, err := tx.ExecContext(ctx, `
        UPDATE launch_payment_authorizations
        SET stripe_session_id = $3,
            status = 'submitted',
            updated_at = NOW()
        WHERE request_id = $1
          AND stripe_coupon_id = $2
          AND payment_kind = 'checkout'
          AND status = 'coupon_created'
          AND stripe_session_id IS NULL
          AND user_id = $4
          AND plan_id = $5
          AND stripe_customer_id = $6
          AND stripe_price_id = $7
          AND NOW() < discount_ends_at
    `,
		requestID,
		couponID,
		record.StripeSessionID,
		record.UserID,
		record.PlanID,
		record.StripeCustomerID,
		record.PurchaseStripePriceID,
	)

	if err := requireLaunchPaymentWrite(
		result,
		err,
	); err != nil {
		return err
	}

	err = tx.QueryRowContext(ctx, `
        INSERT INTO billing_checkout_sessions (
            user_id,
            plan_id,
            stripe_session_id,
            stripe_customer_id,
            stripe_subscription_id,
            status,
            purchase_stripe_price_id,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, '', 'created', $5, $6, $6)
        RETURNING id, created_at, updated_at
    `,
		record.UserID,
		record.PlanID,
		record.StripeSessionID,
		record.StripeCustomerID,
		record.PurchaseStripePriceID,
		time.Now().UTC(),
	).Scan(
		&record.ID,
		&record.CreatedAt,
		&record.UpdatedAt,
	)

	if err != nil {
		return err
	}

	return tx.Commit()
}
