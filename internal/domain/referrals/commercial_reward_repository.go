package referrals

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"
)

// CommercialSubscriptionPayment is internal billing evidence.
// It must never be populated directly from a public HTTP request.
type CommercialSubscriptionPayment struct {
	UserID uint
	PlanID uint

	InvoiceID      string
	CustomerID     string
	SubscriptionID string
	PriceID        string

	AccountFamily   string
	BillingInterval string
	Currency        string

	AmountPaidPence int64
	PaidAt          time.Time
}

type CommercialQualificationResult struct {
	Qualified             bool
	RedemptionID          uint
	ReferrerID            uint
	PointsAwarded         int
	DiscountMonthsAwarded int
}

var errCommercialPaymentBinding = errors.New(
	"commercial subscription payment binding mismatch",
)

var errCommercialReferralNotEligible = errors.New(
	"commercial referral is not eligible",
)

var commercialPaymentIdentifier = regexp.MustCompile(
	`^[A-Za-z0-9_]+$`,
)

func validCommercialPaymentID(
	value string,
	prefix string,
) bool {
	return len(value) > len(prefix) &&
		len(value) <= 255 &&
		value[:len(prefix)] == prefix &&
		commercialPaymentIdentifier.MatchString(value)
}

func commercialCleaningFamily(family string) bool {
	switch family {
	case "solo", "duo", "small_team", "company":
		return true
	default:
		return false
	}
}

func validCommercialSubscriptionFamily(family string) bool {
	if commercialCleaningFamily(family) {
		return true
	}

	switch family {
	case "household", "business_client", "recruiter":
		return true
	default:
		return false
	}
}

func validateCommercialSubscriptionPayment(
	payment CommercialSubscriptionPayment,
	now time.Time,
) error {
	if payment.UserID == 0 ||
		payment.PlanID == 0 ||
		payment.AmountPaidPence <= 0 ||
		payment.Currency != "gbp" ||
		payment.PaidAt.IsZero() ||
		now.IsZero() ||
		payment.PaidAt.After(now) ||
		!validCommercialSubscriptionFamily(payment.AccountFamily) ||
		!validCommercialPaymentID(payment.InvoiceID, "in_") ||
		!validCommercialPaymentID(payment.CustomerID, "cus_") ||
		!validCommercialPaymentID(payment.SubscriptionID, "sub_") ||
		!validCommercialPaymentID(payment.PriceID, "price_") {
		return ErrInvalidInput
	}

	if payment.BillingInterval != "monthly" &&
		payment.BillingInterval != "annual" {
		return ErrInvalidInput
	}

	return nil
}

func lockCommercialReferralAccount(
	ctx context.Context,
	tx *sql.Tx,
	userID uint,
) error {
	var id uint

	return tx.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE id = $1
        FOR UPDATE
    `, userID).Scan(&id)
}

func recordCommercialSubscriptionPaymentTx(
	ctx context.Context,
	tx *sql.Tx,
	payment CommercialSubscriptionPayment,
) error {
	if err := recordCommercialPaymentHistoryTx(
		ctx, tx, payment,
	); err != nil {
		return err
	}

	return applyStoredCommercialReversalTx(ctx, tx, payment)
}

func recordCommercialPaymentHistoryTx(
	ctx context.Context,
	tx *sql.Tx,
	payment CommercialSubscriptionPayment,
) error {
	if err := lockCommercialPaymentInvoiceTx(
		ctx, tx, payment.InvoiceID,
	); err != nil {
		return err
	}

	var ownershipValid bool

	err := tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM billing_customers bc
            JOIN users u
              ON u.id = bc.user_id
            JOIN user_subscriptions us
              ON us.user_id = u.id
            JOIN subscription_plans sp
              ON sp.id = us.plan_id
            WHERE u.id = $1
              AND sp.id = $2
              AND bc.stripe_customer_id = $3
              AND us.stripe_subscription_id = $4
              AND sp.stripe_price_id = $5
              AND u.account_family = $6
              AND sp.plan_type = $6
              AND sp.billing_interval = $7
              AND sp.role_type = u.role
              AND sp.subscription_tier IN (
                  'standard', 'premium'
              )
        )
    `,
		payment.UserID,
		payment.PlanID,
		payment.CustomerID,
		payment.SubscriptionID,
		payment.PriceID,
		payment.AccountFamily,
		payment.BillingInterval,
	).Scan(&ownershipValid)

	if err != nil {
		return err
	}

	if !ownershipValid {
		return errCommercialPaymentBinding
	}

	_, err = tx.ExecContext(ctx, `
        INSERT INTO commercial_subscription_payments (
            stripe_invoice_id,
            user_id,
            plan_id,
            stripe_customer_id,
            stripe_subscription_id,
            stripe_price_id,
            account_family,
            billing_interval,
            currency,
            amount_paid_pence,
            paid_at
        )
        VALUES (
            $1, $2, $3, $4, $5, $6,
            $7, $8, $9, $10, $11
        )
        ON CONFLICT (stripe_invoice_id)
        DO NOTHING
    `,
		payment.InvoiceID,
		payment.UserID,
		payment.PlanID,
		payment.CustomerID,
		payment.SubscriptionID,
		payment.PriceID,
		payment.AccountFamily,
		payment.BillingInterval,
		payment.Currency,
		payment.AmountPaidPence,
		payment.PaidAt.UTC().Truncate(time.Second),
	)

	if err != nil {
		return err
	}

	var exactBinding bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM commercial_subscription_payments
            WHERE stripe_invoice_id = $1
              AND user_id = $2
              AND plan_id = $3
              AND stripe_customer_id = $4
              AND stripe_subscription_id = $5
              AND stripe_price_id = $6
              AND account_family = $7
              AND billing_interval = $8
              AND currency = $9
              AND amount_paid_pence = $10
              AND paid_at = $11
        )
    `,
		payment.InvoiceID,
		payment.UserID,
		payment.PlanID,
		payment.CustomerID,
		payment.SubscriptionID,
		payment.PriceID,
		payment.AccountFamily,
		payment.BillingInterval,
		payment.Currency,
		payment.AmountPaidPence,
		payment.PaidAt.UTC().Truncate(time.Second),
	).Scan(&exactBinding)

	if err != nil {
		return err
	}

	if !exactBinding {
		return errCommercialPaymentBinding
	}

	return nil
}

// RecordCommercialSubscriptionPayment records trusted billing
// evidence without granting any referral reward.
func (r *SQLRepository) RecordCommercialSubscriptionPayment(
	ctx context.Context,
	payment CommercialSubscriptionPayment,
) error {
	if err := validateCommercialSubscriptionPayment(
		payment, time.Now().UTC(),
	); err != nil {
		return err
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := lockCommercialPaymentInvoiceTx(
		ctx, tx, payment.InvoiceID,
	); err != nil {
		return err
	}

	if err := lockCommercialReferralAccount(
		ctx, tx, payment.UserID,
	); err != nil {
		return err
	}

	if err := recordCommercialSubscriptionPaymentTx(
		ctx, tx, payment,
	); err != nil {
		return err
	}

	return tx.Commit()
}

// qualifyCommercialReferralTx requires independently verified
// first-payment history and programme eligibility from billing.
// It is deliberately not connected to a public endpoint.
func qualifyCommercialReferralTx(
	ctx context.Context,
	tx *sql.Tx,
	payment CommercialSubscriptionPayment,
	programme string,
	premiumBenefitEndsAt *time.Time,
) (CommercialQualificationResult, error) {
	var result CommercialQualificationResult

	if programme != "launch" &&
		programme != "permanent" {
		return result, ErrInvalidInput
	}

	if programme == "permanent" &&
		premiumBenefitEndsAt != nil {
		return result, ErrInvalidInput
	}

	if premiumBenefitEndsAt != nil &&
		!premiumBenefitEndsAt.After(payment.PaidAt) {
		return result, ErrInvalidInput
	}

	var redemptionID uint
	var referrerID uint
	var referrerFamily string
	var referredFamily string

	err := tx.QueryRowContext(ctx, `
        SELECT
            rr.id,
            rr.referrer_id,
            COALESCE(referrer.account_family, ''),
            COALESCE(referred.account_family, '')
        FROM referral_redemptions rr
        JOIN users referrer
          ON referrer.id = rr.referrer_id
        JOIN users referred
          ON referred.id = rr.referred_user_id
        WHERE rr.referred_user_id = $1
          AND rr.referrer_id <> rr.referred_user_id
          AND rr.status = 'pending'
          AND rr.reward_applied = FALSE
          AND referrer.account_status = 'active'
          AND referred.account_status = 'active'
          AND rr.created_at AT TIME ZONE 'UTC' <= $2
        FOR UPDATE OF rr
    `,
		payment.UserID,
		payment.PaidAt.UTC(),
	).Scan(
		&redemptionID,
		&referrerID,
		&referrerFamily,
		&referredFamily,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}

	if err != nil {
		return result, err
	}

	if referredFamily != payment.AccountFamily {
		return result, errCommercialPaymentBinding
	}

	earnedDiscountEligible :=
		programme == "permanent" &&
			payment.BillingInterval == "monthly" &&
			commercialCleaningFamily(referrerFamily) &&
			commercialCleaningFamily(referredFamily)

	var firstInvoiceID string
	var fullyRefunded bool
	var disputeLost bool

	err = tx.QueryRowContext(ctx, `
        SELECT
            stripe_invoice_id,
            fully_refunded,
            dispute_lost
        FROM commercial_subscription_payments
        WHERE user_id = $1
        ORDER BY paid_at, stripe_invoice_id
        LIMIT 1
    `, payment.UserID).Scan(
		&firstInvoiceID,
		&fullyRefunded,
		&disputeLost,
	)

	if err != nil {
		return result, err
	}

	if firstInvoiceID != payment.InvoiceID ||
		fullyRefunded ||
		disputeLost {
		return result, nil
	}

	inserted, err := tx.ExecContext(ctx, `
        INSERT INTO commercial_referral_qualifications (
            redemption_id,
            referrer_id,
            referred_user_id,
            qualifying_invoice_id,
            programme,
            qualified_at,
            premium_benefit_ends_at,
            points_awarded
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, 2)
        ON CONFLICT (redemption_id)
        DO NOTHING
    `,
		redemptionID,
		referrerID,
		payment.UserID,
		payment.InvoiceID,
		programme,
		payment.PaidAt.UTC(),
		premiumBenefitEndsAt,
	)

	if err != nil {
		return result, err
	}

	affected, err := inserted.RowsAffected()
	if err != nil {
		return result, err
	}

	if affected == 0 {
		return result, nil
	}

	if affected != 1 {
		return result, errCommercialReferralNotEligible
	}

	if earnedDiscountEligible {
		_, err = tx.ExecContext(ctx, `
            INSERT INTO commercial_referral_discount_rewards (
                redemption_id,
                beneficiary_user_id,
                reward_kind,
                discount_percentage
            )
            VALUES ($1, $2, 'earned', 20)
        `, redemptionID, referrerID)

		if err != nil {
			return result, err
		}

		result.DiscountMonthsAwarded = 1
	}

	updated, err := tx.ExecContext(ctx, `
        UPDATE referral_redemptions
        SET status = 'qualified',
            reward_applied = TRUE,
            updated_at = NOW()
        WHERE id = $1
          AND status = 'pending'
          AND reward_applied = FALSE
    `, redemptionID)

	if err != nil {
		return result, err
	}

	affected, err = updated.RowsAffected()
	if err != nil {
		return result, err
	}

	if affected != 1 {
		return result, errCommercialReferralNotEligible
	}

	result.Qualified = true
	result.RedemptionID = redemptionID
	result.ReferrerID = referrerID
	result.PointsAwarded = 2

	return result, nil
}
