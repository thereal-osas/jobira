package referrals

import (
	"context"
	"database/sql"
	"time"
)

type CommercialPaidAuthorizationEvidence struct {
	RequestID           string
	RewardID            uint
	CouponID            string
	SessionID           string
	ProductID           string
	BaseAmountPence     int64
	DiscountAmountPence int64
	Payment             CommercialSubscriptionPayment
	Verified            bool
}

func validateCommercialPaidAuthorization(
	authorization *CommercialPaymentAuthorization,
	evidence CommercialPaidAuthorizationEvidence,
	now time.Time,
) error {
	if authorization == nil ||
		!evidence.Verified ||
		now.IsZero() {
		return errCommercialAuthorizationInvalid
	}

	payment := evidence.Payment

	if err := validateCommercialSubscriptionPayment(
		payment, now,
	); err != nil {
		return err
	}

	if err := validateCommercialCouponBinding(
		payment.UserID,
		evidence.RequestID,
		evidence.CouponID,
	); err != nil {
		return err
	}

	discount, payable, err :=
		commercialAuthorizationAmounts(
			evidence.BaseAmountPence,
		)

	if err != nil {
		return err
	}

	if evidence.RewardID == 0 ||
		authorization.RewardID != evidence.RewardID ||
		authorization.RequestID != evidence.RequestID ||
		authorization.UserID != payment.UserID ||
		authorization.PlanID != payment.PlanID ||
		authorization.CustomerID != payment.CustomerID ||
		authorization.PriceID != payment.PriceID ||
		authorization.ProductID != evidence.ProductID ||
		authorization.CouponID != evidence.CouponID ||
		!validCommercialPaymentID(
			evidence.ProductID, "prod_",
		) ||
		payment.BillingInterval != "monthly" ||
		!commercialCleaningFamily(payment.AccountFamily) ||
		authorization.BaseAmountPence != evidence.BaseAmountPence ||
		authorization.DiscountAmountPence != discount ||
		evidence.DiscountAmountPence != discount ||
		authorization.PayableAmountPence != payable ||
		payment.AmountPaidPence != payable ||
		authorization.AuthorizedAt.IsZero() ||
		!authorization.ExpiresAt.After(
			authorization.AuthorizedAt,
		) ||
		payment.PaidAt.Before(
			authorization.AuthorizedAt.Truncate(time.Second),
		) ||
		!payment.PaidAt.Before(authorization.ExpiresAt) {
		return errCommercialAuthorizationInvalid
	}

	switch authorization.Status {
	case "submitted", "paid":
	default:
		return errCommercialAuthorizationInvalid
	}

	switch authorization.Kind {
	case "checkout":
		if !validCommercialPaymentID(
			evidence.SessionID, "cs_",
		) ||
			authorization.SessionID != evidence.SessionID {
			return errCommercialAuthorizationInvalid
		}

	case "renewal":
		if evidence.SessionID != "" ||
			authorization.SessionID != "" ||
			authorization.SubscriptionID != payment.SubscriptionID ||
			authorization.InvoiceID != payment.InvoiceID {
			return errCommercialAuthorizationInvalid
		}

	default:
		return errCommercialAuthorizationInvalid
	}

	if authorization.SubscriptionID != "" &&
		authorization.SubscriptionID != payment.SubscriptionID {
		return errCommercialAuthorizationInvalid
	}

	if authorization.InvoiceID != "" &&
		authorization.InvoiceID != payment.InvoiceID {
		return errCommercialAuthorizationInvalid
	}

	if authorization.Status == "paid" &&
		(authorization.SubscriptionID != payment.SubscriptionID ||
			authorization.InvoiceID != payment.InvoiceID) {
		return errCommercialAuthorizationInvalid
	}

	return nil
}

const commercialAuthorizationPaymentCheck = `
SELECT EXISTS (
    SELECT 1
    FROM commercial_subscription_payments p
    WHERE p.stripe_invoice_id = $1
      AND p.user_id = $2
      AND p.plan_id = $3
      AND p.stripe_customer_id = $4
      AND p.stripe_subscription_id = $5
      AND p.stripe_price_id = $6
      AND p.account_family = $7
      AND p.billing_interval = 'monthly'
      AND p.currency = 'gbp'
      AND p.amount_paid_pence = $8
      AND date_trunc('second',p.paid_at) = $9
      AND (
          $10::boolean
          OR (
              p.fully_refunded = FALSE
              AND p.dispute_lost = FALSE
          )
      )
)
`

const commercialAuthorizationConsumedCheck = `
SELECT EXISTS (
    SELECT 1
    FROM commercial_referral_discount_rewards
    WHERE id = $1
      AND beneficiary_user_id = $2
      AND reservation_key = $3
      AND stripe_invoice_id = $4
      AND status = 'consumed'
      AND discount_percentage = 20
)
`

const commercialAuthorizationMarkPaid = `
UPDATE commercial_referral_payment_authorizations
SET stripe_subscription_id = $4,
    stripe_invoice_id = $5,
    status = 'paid'
WHERE request_id = $1
  AND user_id = $2
  AND reward_id = $3
  AND stripe_coupon_id = $6
  AND status = 'submitted'
  AND (
      stripe_subscription_id IS NULL
      OR stripe_subscription_id = $4
  )
  AND (
      stripe_invoice_id IS NULL
      OR stripe_invoice_id = $5
  )
`

// Must execute inside the existing verified payment
// transaction, after payment recording and before
// referral qualification.
//
// The caller must already hold the required account locks
// and independently verify the Stripe invoice, coupon,
// product, checkout session and payment evidence.
//
// This function never commits independently.
func completeCommercialPaidAuthorizationTx(
	ctx context.Context,
	tx *sql.Tx,
	evidence CommercialPaidAuthorizationEvidence,
) error {
	authorization, err := readCommercialAuthorizationTx(
		ctx, tx, evidence.RequestID,
	)

	if err != nil {
		return err
	}

	if err := validateCommercialPaidAuthorization(
		authorization,
		evidence,
		time.Now().UTC(),
	); err != nil {
		return err
	}

	payment := evidence.Payment

	var recorded bool

	err = tx.QueryRowContext(
		ctx,
		commercialAuthorizationPaymentCheck,
		payment.InvoiceID,
		payment.UserID,
		payment.PlanID,
		payment.CustomerID,
		payment.SubscriptionID,
		payment.PriceID,
		payment.AccountFamily,
		payment.AmountPaidPence,
		payment.PaidAt.UTC().Truncate(time.Second),
		authorization.Status == "paid",
	).Scan(&recorded)

	if err != nil {
		return err
	}

	if !recorded {
		return errCommercialAuthorizationInvalid
	}

	if authorization.Status != "paid" {
		consumption := commercialDiscountConsumption{
			RewardID:            authorization.RewardID,
			BeneficiaryUserID:   payment.UserID,
			ReservationKey:      authorization.RequestID,
			InvoiceID:           payment.InvoiceID,
			BasePricePence:      evidence.BaseAmountPence,
			DiscountAmountPence: evidence.DiscountAmountPence,
			AmountPaidPence:     payment.AmountPaidPence,
			PaidAt:              payment.PaidAt,
		}

		if err := consumeCommercialDiscountTx(
			ctx, tx, consumption,
		); err != nil {
			return err
		}
	}

	var consumed bool

	err = tx.QueryRowContext(
		ctx,
		commercialAuthorizationConsumedCheck,
		authorization.RewardID,
		payment.UserID,
		authorization.RequestID,
		payment.InvoiceID,
	).Scan(&consumed)

	if err != nil {
		return err
	}

	if !consumed {
		return errCommercialAuthorizationInvalid
	}

	if authorization.Status == "paid" {
		return nil
	}

	result, err := tx.ExecContext(
		ctx,
		commercialAuthorizationMarkPaid,
		authorization.RequestID,
		payment.UserID,
		authorization.RewardID,
		payment.SubscriptionID,
		payment.InvoiceID,
		evidence.CouponID,
	)

	if err != nil {
		return err
	}

	return requireCommercialAuthorizationUpdate(result)
}
