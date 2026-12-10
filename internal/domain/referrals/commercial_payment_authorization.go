package referrals

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

var errCommercialAuthorizationInvalid = errors.New("invalid commercial referral authorization")

type CommercialAuthorizationRequest struct {
	UserID          uint
	PlanID          uint
	RequestID       string
	Kind            string
	CustomerID      string
	PriceID         string
	ProductID       string
	SubscriptionID  string
	InvoiceID       string
	BaseAmountPence int64
	ExpiresAt       time.Time
}

type CommercialPaymentAuthorization struct {
	RequestID           string
	RewardID            uint
	UserID              uint
	PlanID              uint
	Kind                string
	CustomerID          string
	PriceID             string
	ProductID           string
	SubscriptionID      string
	InvoiceID           string
	CouponID            string
	SessionID           string
	BaseAmountPence     int64
	DiscountAmountPence int64
	PayableAmountPence  int64
	AuthorizedAt        time.Time
	ExpiresAt           time.Time
	Status              string
}

func validateCommercialAuthorizationRequest(
	request CommercialAuthorizationRequest,
	now time.Time,
) error {
	if now.IsZero() ||
		request.UserID == 0 ||
		request.PlanID == 0 ||
		!commercialReservationPattern.MatchString(request.RequestID) ||
		!validCommercialPaymentID(request.CustomerID, "cus_") ||
		!validCommercialPaymentID(request.PriceID, "price_") ||
		!validCommercialPaymentID(request.ProductID, "prod_") ||
		request.BaseAmountPence < 3 ||
		request.BaseAmountPence > 2147483647 ||
		!request.ExpiresAt.After(now) ||
		request.ExpiresAt.After(now.Add(24*time.Hour)) {
		return errCommercialAuthorizationInvalid
	}

	switch request.Kind {
	case "checkout":
		if request.SubscriptionID != "" ||
			request.InvoiceID != "" {
			return errCommercialAuthorizationInvalid
		}

	case "renewal":
		if !validCommercialPaymentID(request.SubscriptionID, "sub_") ||
			!validCommercialPaymentID(request.InvoiceID, "in_") {
			return errCommercialAuthorizationInvalid
		}

	default:
		return errCommercialAuthorizationInvalid
	}

	return nil
}

func commercialAuthorizationAmounts(
	base int64,
) (discount, payable int64, err error) {
	if base < 3 || base > 2147483647 {
		return 0, 0, errCommercialAuthorizationInvalid
	}

	discount = (base*20 + 50) / 100
	payable = base - discount

	if discount <= 0 || payable <= 0 {
		return 0, 0, errCommercialAuthorizationInvalid
	}

	return discount, payable, nil
}

func verifyCommercialAuthorizationBinding(
	stored *CommercialPaymentAuthorization,
	request CommercialAuthorizationRequest,
) error {
	discount, payable, err :=
		commercialAuthorizationAmounts(request.BaseAmountPence)

	if err != nil {
		return err
	}

	if stored == nil ||
		stored.RewardID == 0 ||
		stored.RequestID != request.RequestID ||
		stored.UserID != request.UserID ||
		stored.PlanID != request.PlanID ||
		stored.Kind != request.Kind ||
		stored.CustomerID != request.CustomerID ||
		stored.PriceID != request.PriceID ||
		stored.ProductID != request.ProductID ||
		stored.BaseAmountPence != request.BaseAmountPence ||
		stored.DiscountAmountPence != discount ||
		stored.PayableAmountPence != payable ||
		!stored.ExpiresAt.Equal(
			request.ExpiresAt.Truncate(time.Microsecond),
		) ||
		stored.AuthorizedAt.IsZero() ||
		!stored.ExpiresAt.After(stored.AuthorizedAt) {
		return errCommercialAuthorizationInvalid
	}

	if request.Kind == "renewal" &&
		(stored.SubscriptionID != request.SubscriptionID ||
			stored.InvoiceID != request.InvoiceID) {
		return errCommercialAuthorizationInvalid
	}

	switch stored.Status {
	case "reserved", "coupon_created", "submitted":
		return nil
	default:
		return errCommercialAuthorizationInvalid
	}
}

const commercialAuthorizationSelect = `
SELECT
    request_id,
    reward_id,
    user_id,
    plan_id,
    authorization_kind,
    stripe_customer_id,
    stripe_price_id,
    stripe_product_id,
    COALESCE(stripe_subscription_id, ''),
    COALESCE(stripe_invoice_id, ''),
    COALESCE(stripe_coupon_id, ''),
    COALESCE(stripe_session_id, ''),
    base_amount_pence,
    discount_amount_pence,
    payable_amount_pence,
    authorized_at,
    authorization_expires_at,
    status
FROM commercial_referral_payment_authorizations
WHERE request_id = $1
FOR UPDATE
`

const commercialAuthorizationEligibility = `
SELECT
    EXISTS (
        SELECT 1
        FROM users u
        JOIN billing_customers bc
          ON bc.user_id = u.id
        JOIN subscription_plans sp
          ON sp.id = $2
        WHERE u.id = $1
          AND u.account_status = 'active'
          AND u.account_family IN (
              'solo','duo','small_team','company'
          )
          AND bc.stripe_customer_id = $3
          AND sp.plan_type = u.account_family
          AND sp.role_type = u.role
          AND sp.is_active = TRUE
          AND sp.billing_interval = 'monthly'
          AND sp.subscription_tier IN ('standard','premium')
          AND sp.stripe_price_id = $4
          AND sp.price_pence = $5
    ),
    (
        SELECT launch_grace_started_at AT TIME ZONE 'UTC'
        FROM platform_access_settings
        ORDER BY id DESC
        LIMIT 1
    )
`

const commercialAuthorizationInsert = `
INSERT INTO commercial_referral_payment_authorizations (
    request_id,
    reward_id,
    user_id,
    plan_id,
    authorization_kind,
    stripe_customer_id,
    stripe_price_id,
    stripe_product_id,
    stripe_subscription_id,
    stripe_invoice_id,
    base_amount_pence,
    discount_amount_pence,
    payable_amount_pence,
    authorization_expires_at
)
VALUES (
    $1,$2,$3,$4,$5,$6,$7,$8,
    NULLIF($9,''),
    NULLIF($10,''),
    $11,$12,$13,$14
)
`

func readCommercialAuthorizationTx(
	ctx context.Context,
	tx *sql.Tx,
	requestID string,
) (*CommercialPaymentAuthorization, error) {
	var result CommercialPaymentAuthorization

	err := tx.QueryRowContext(
		ctx,
		commercialAuthorizationSelect,
		requestID,
	).Scan(
		&result.RequestID,
		&result.RewardID,
		&result.UserID,
		&result.PlanID,
		&result.Kind,
		&result.CustomerID,
		&result.PriceID,
		&result.ProductID,
		&result.SubscriptionID,
		&result.InvoiceID,
		&result.CouponID,
		&result.SessionID,
		&result.BaseAmountPence,
		&result.DiscountAmountPence,
		&result.PayableAmountPence,
		&result.AuthorizedAt,
		&result.ExpiresAt,
		&result.Status,
	)

	if err != nil {
		return nil, err
	}

	return &result, nil
}

// Internal financial boundary.
// The billing caller must independently verify Stripe
// catalogue evidence and first-payment history.
func (r *SQLRepository) ReserveCommercialPaymentAuthorization(
	ctx context.Context,
	request CommercialAuthorizationRequest,
) (*CommercialPaymentAuthorization, error) {
	now := time.Now().UTC()

	request.ExpiresAt =
		request.ExpiresAt.UTC().Truncate(time.Microsecond)

	if err := validateCommercialAuthorizationRequest(
		request, now,
	); err != nil {
		return nil, err
	}

	tx, err := r.db.BeginTx(
		ctx,
		&sql.TxOptions{
			Isolation: sql.LevelSerializable,
		},
	)

	if err != nil {
		return nil, err
	}

	defer tx.Rollback()

	if err := lockCommercialReferralAccount(
		ctx, tx, request.UserID,
	); err != nil {
		return nil, err
	}

	var eligible bool
	var launchStart sql.NullTime

	err = tx.QueryRowContext(
		ctx,
		commercialAuthorizationEligibility,
		request.UserID,
		request.PlanID,
		request.CustomerID,
		request.PriceID,
		request.BaseAmountPence,
	).Scan(
		&eligible,
		&launchStart,
	)

	if err != nil {
		return nil, err
	}

	if !eligible ||
		!launchStart.Valid ||
		!permanentReferralProgrammeActive(
			true,
			launchStart.Time.UTC(),
			now,
		) {
		return nil, errCommercialAuthorizationInvalid
	}

	existing, err := readCommercialAuthorizationTx(
		ctx, tx, request.RequestID,
	)

	if err == nil {
		if err := verifyCommercialAuthorizationBinding(
			existing, request,
		); err != nil {
			return nil, err
		}

		if !existing.ExpiresAt.After(time.Now().UTC()) {
			return nil, errCommercialAuthorizationInvalid
		}

		if err := tx.Commit(); err != nil {
			return nil, err
		}

		return existing, nil
	}

	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	reward, err := reserveCommercialDiscountTx(
		ctx,
		tx,
		request.UserID,
		request.RequestID,
	)

	if err != nil {
		return nil, err
	}

	if reward == nil ||
		reward.RewardID == 0 ||
		reward.BeneficiaryUserID != request.UserID ||
		reward.ReservationKey != request.RequestID ||
		reward.DiscountPercentage != 20 {
		return nil, errCommercialAuthorizationInvalid
	}

	discount, payable, err :=
		commercialAuthorizationAmounts(request.BaseAmountPence)

	if err != nil {
		return nil, err
	}

	_, err = tx.ExecContext(
		ctx,
		commercialAuthorizationInsert,
		request.RequestID,
		reward.RewardID,
		request.UserID,
		request.PlanID,
		request.Kind,
		request.CustomerID,
		request.PriceID,
		request.ProductID,
		request.SubscriptionID,
		request.InvoiceID,
		request.BaseAmountPence,
		discount,
		payable,
		request.ExpiresAt,
	)

	if err != nil {
		return nil, err
	}

	result, err := readCommercialAuthorizationTx(
		ctx, tx, request.RequestID,
	)

	if err != nil {
		return nil, err
	}

	if err := verifyCommercialAuthorizationBinding(
		result, request,
	); err != nil {
		return nil, err
	}

	if !result.ExpiresAt.After(time.Now().UTC()) {
		return nil, errCommercialAuthorizationInvalid
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}
