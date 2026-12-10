package billing

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"
)

func (r *SQLRepository) RenewUserSubscriptionWithPlan(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
	planID uint,
	stripePriceID string,
) error {
	return r.renewUserSubscriptionWithSeatEvidence(
		ctx,
		stripeCustomerID,
		stripeSubscriptionID,
		periodStart,
		periodEnd,
		planID,
		stripePriceID,
		nil,
		nil,
	)
}

func (r *SQLRepository) renewUserSubscriptionWithSeatEvidence(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
	planID uint,
	stripePriceID string,
	evidence *companySeatPaymentEvidence,
	items *resolvedCompanySeatItems,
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

	if planID == 0 || strings.TrimSpace(stripePriceID) == "" {
		return ErrInvalidInput
	}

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

	var verifiedSeats *verifiedCompanySeatPayment

	if evidence != nil || items != nil {
		if evidence == nil ||
			items == nil ||
			items.BasePriceID != stripePriceID {
			return ErrInvalidCompanySeatPayment
		}

		expected := companySeatPaymentExpectation{
			UserID:         userID,
			PlanID:         planID,
			CustomerID:     stripeCustomerID,
			SubscriptionID: stripeSubscriptionID,
			PeriodStart:    periodStart,
			PeriodEnd:      periodEnd,
			Items:          *items,
		}

		if companySeatInvoiceHasProration(*evidence) {
			var alreadyApplied bool

			err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM company_paid_seat_entitlements
            WHERE user_id = $1
              AND plan_id = $2
              AND stripe_subscription_id = $3
              AND stripe_subscription_item_id = $4
              AND stripe_price_id = $5
              AND stripe_invoice_id = $6
              AND billing_interval = $7
              AND quantity = $8
              AND paid_period_end = $9
        )
    `,
				userID,
				planID,
				stripeSubscriptionID,
				items.SeatItemID,
				items.SeatPriceID,
				evidence.InvoiceID,
				items.Interval,
				items.Quantity,
				periodEnd,
			).Scan(&alreadyApplied)

			if err != nil {
				return err
			}

			if alreadyApplied {
				return nil
			}

			previousQuantity, lookupErr :=
				previousPaidCompanySeatQuantity(
					ctx, tx, expected,
				)

			if lookupErr != nil {
				return lookupErr
			}

			if err := markBoundCompanySeatPurchasePaid(
				ctx, tx, *evidence, expected, previousQuantity,
			); err != nil {
				return err
			}
			verifiedSeats, err = verifyCompanySeatProration(
				*evidence,
				expected,
				previousQuantity,
				time.Now().UTC(),
			)
		} else {
			verifiedSeats, err = verifyCompanySeatPayment(
				*evidence,
				expected,
				time.Now().UTC(),
			)
		}

		if err != nil {
			return err
		}
	}

	var validPriceMapping bool

	err = tx.QueryRowContext(
		ctx,
		`SELECT EXISTS (
            SELECT 1
            FROM subscription_plans
            WHERE id = $1
              AND stripe_price_id = $2
              AND is_active = true
        )`,
		planID,
		stripePriceID,
	).Scan(&validPriceMapping)

	if err != nil {
		return err
	}

	if !validPriceMapping {
		return ErrSubscriptionPriceMismatch
	}

	// Preserve existing Stripe subscription and period safeguards.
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
			status = 'active',
                        plan_id = $7,
			current_period_start = $1,
			current_period_end = $2,
			updated_at = $3
		WHERE stripe_subscription_id = $4
		  AND EXISTS (
                        SELECT 1
                        FROM subscription_plans
                        WHERE id = $7
                          AND stripe_price_id = $8
                          AND is_active = true
                  )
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
		stripeCustomerID, planID, stripePriceID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		err = tx.QueryRowContext(
			ctx,
			`SELECT EXISTS (
                SELECT 1
                FROM subscription_plans
                WHERE id = $1
                  AND stripe_price_id = $2
                  AND is_active = true
            )`,
			planID,
			stripePriceID,
		).Scan(&validPriceMapping)

		if err != nil {
			return err
		}

		if !validPriceMapping {
			return ErrSubscriptionPriceMismatch
		}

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

	if verifiedSeats != nil {
		if err := persistVerifiedCompanySeats(
			ctx,
			tx,
			verifiedSeats,
			stripePriceID,
		); err != nil {
			return err
		}
	}

	return tx.Commit()
}
