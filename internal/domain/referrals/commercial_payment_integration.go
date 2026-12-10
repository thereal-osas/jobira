package referrals

import (
	"context"
	"database/sql"
	"time"
)

type commercialVerifiedPaymentRequest struct {
	Payment CommercialSubscriptionPayment

	PaymentHistoryVerified bool
	FirstPaidInvoiceID     string

	LaunchStart   time.Time
	LaunchEnabled bool

	Discount                      *commercialDiscountConsumption
	DiscountAuthorizationVerified bool
	PaidAuthorization             *CommercialPaidAuthorizationEvidence
}

type commercialVerifiedPaymentResult struct {
	Qualification    CommercialQualificationResult
	DiscountConsumed bool
}

func validateCommercialVerifiedPayment(
	request commercialVerifiedPaymentRequest,
	now time.Time,
) error {
	if err := validateCommercialSubscriptionPayment(
		request.Payment, now,
	); err != nil {
		return err
	}

	if !request.PaymentHistoryVerified ||
		!validCommercialPaymentID(
			request.FirstPaidInvoiceID, "in_",
		) {
		return errCommercialPaymentBinding
	}

	if request.LaunchEnabled &&
		request.LaunchStart.IsZero() {
		return ErrInvalidInput
	}

	if request.Discount == nil {
		if request.DiscountAuthorizationVerified {
			return errCommercialDiscountBinding
		}

		return nil
	}

	if !request.DiscountAuthorizationVerified ||
		request.Payment.BillingInterval != "monthly" ||
		!commercialCleaningFamily(
			request.Payment.AccountFamily,
		) {
		return errCommercialDiscountBinding
	}

	if err := validateCommercialDiscountConsumption(
		*request.Discount, now,
	); err != nil {
		return err
	}

	discount := request.Discount
	payment := request.Payment

	if discount.BeneficiaryUserID != payment.UserID ||
		discount.InvoiceID != payment.InvoiceID ||
		discount.AmountPaidPence != payment.AmountPaidPence ||
		!discount.PaidAt.UTC().Truncate(time.Second).Equal(
			payment.PaidAt.UTC().Truncate(time.Second),
		) {
		return errCommercialDiscountBinding
	}

	if !permanentReferralProgrammeActive(
		request.LaunchEnabled,
		request.LaunchStart,
		payment.PaidAt,
	) {
		return errCommercialDiscountBinding
	}

	return nil
}

// This transaction is intentionally internal until billing
// supplies independently verified Stripe evidence.
func processCommercialVerifiedPaymentTx(
	ctx context.Context,
	tx *sql.Tx,
	request commercialVerifiedPaymentRequest,
) (commercialVerifiedPaymentResult, error) {
	var result commercialVerifiedPaymentResult

	if err := validateCommercialVerifiedPayment(
		request, time.Now().UTC(),
	); err != nil {
		return result, err
	}

	if err := validateCommercialAuthorizationConnection(
		request,
	); err != nil {
		return result, err
	}

	payment := request.Payment

	if err := lockCommercialPaymentInvoiceTx(
		ctx, tx, payment.InvoiceID,
	); err != nil {
		return result, err
	}

	// Lock the referred account and any existing referrer
	// in deterministic order before changing reward state.
	rows, err := tx.QueryContext(ctx, `
        SELECT u.id
        FROM users u
        WHERE u.id = $1
           OR u.id IN (
               SELECT rr.referrer_id
               FROM referral_redemptions rr
               WHERE rr.referred_user_id = $1
           )
        ORDER BY u.id
        FOR UPDATE OF u
    `, payment.UserID)

	if err != nil {
		return result, err
	}

	foundOwner := false

	for rows.Next() {
		var id uint

		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return result, err
		}

		if id == payment.UserID {
			foundOwner = true
		}
	}

	rowErr := rows.Err()
	closeErr := rows.Close()

	if rowErr != nil {
		return result, rowErr
	}

	if closeErr != nil {
		return result, closeErr
	}

	if !foundOwner {
		return result, errCommercialPaymentBinding
	}

	if err := recordCommercialPaymentHistoryTx(
		ctx, tx, payment,
	); err != nil {
		return result, err
	}

	if request.Discount != nil {
		if err := completeCommercialPaidAuthorizationTx(
			ctx,
			tx,
			*request.PaidAuthorization,
		); err != nil {
			return result, err
		}

		result.DiscountConsumed = true
	}

	if err := applyStoredCommercialReversalTx(
		ctx, tx, payment,
	); err != nil {
		return result, err
	}

	// Renewals and later subscriptions must never generate
	// another first-payment referral reward.
	if request.FirstPaidInvoiceID != payment.InvoiceID {
		return result, nil
	}

	if request.LaunchStart.IsZero() {
		return result, nil
	}

	start := request.LaunchStart.UTC()
	paidAt := payment.PaidAt.UTC()

	launchDiscountStart := start.AddDate(0, 2, 0)
	permanentStart := start.AddDate(0, 4, 0)

	var programme string
	var benefitEndsAt *time.Time

	switch {
	case !paidAt.Before(permanentStart):
		programme = "permanent"

	case request.LaunchEnabled &&
		!paidAt.Before(launchDiscountStart) &&
		paidAt.Before(permanentStart):

		programme = "launch"
		expiry := permanentStart
		benefitEndsAt = &expiry

	default:
		return result, nil
	}

	qualification, err := qualifyCommercialReferralTx(
		ctx,
		tx,
		payment,
		programme,
		benefitEndsAt,
	)

	if err != nil {
		return result, err
	}

	result.Qualification = qualification

	return result, nil
}

func (r *SQLRepository) processCommercialVerifiedPaymentOnce(
	ctx context.Context,
	request commercialVerifiedPaymentRequest,
) (commercialVerifiedPaymentResult, error) {
	var empty commercialVerifiedPaymentResult

	tx, err := r.db.BeginTx(
		ctx,
		&sql.TxOptions{
			Isolation: sql.LevelSerializable,
		},
	)

	if err != nil {
		return empty, err
	}

	defer tx.Rollback()

	result, err := processCommercialVerifiedPaymentTx(
		ctx, tx, request,
	)

	if err != nil {
		return empty, err
	}

	if err := tx.Commit(); err != nil {
		return empty, err
	}

	return result, nil
}
