package accountclosure

import (
	"context"
	"database/sql"
)

type financialQueryReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

const financialObligationsQuery = `
WITH owned_bookings AS (
    SELECT b.*
    FROM bookings b
    WHERE b.client_id = $1
       OR b.cleaner_id = $1
       OR EXISTS (
           SELECT 1
           FROM companies c
           WHERE c.owner_id = $1
             AND (
                 c.id = b.hiring_company_id
                 OR c.id = b.provider_company_id
             )
       )
)
SELECT
    (
        SELECT COUNT(*)
        FROM owned_bookings
        WHERE status IN ('pending', 'confirmed', 'in_progress')
           OR (status = 'completed' AND closed_at IS NULL)
    ),
    (
        SELECT COUNT(*)
        FROM booking_rate_agreements a
        JOIN owned_bookings b ON b.id = a.booking_id
        WHERE b.closed_at IS NULL
          AND b.status NOT IN ('cancelled')
    ),
    (
        SELECT COUNT(*)
        FROM reports r
        WHERE (
            r.reporter_id = $1
            OR r.reported_user_id = $1
            OR EXISTS (
                SELECT 1 FROM owned_bookings b
                WHERE b.id = r.booking_id
            )
        )
        AND r.status NOT IN ('resolved', 'dismissed')
    ) + (
        SELECT COUNT(*)
        FROM owned_bookings
        WHERE no_show_status IN ('reported', 'disputed')
    ),
    (
        SELECT COUNT(*)
        FROM job_posting_payments
        WHERE user_id = $1
          AND status = 'pending'
    ),
    (
        SELECT COUNT(*)
        FROM user_subscriptions s
        WHERE s.user_id = $1
          AND NULLIF(BTRIM(s.stripe_subscription_id), '') IS NOT NULL
          AND (
              s.status NOT IN (
                  'cancelled',
                  'canceled',
                  'incomplete_expired'
              )
              OR NOT EXISTS (
                  SELECT 1
                  FROM account_closure_cancellation_evidence e
                  JOIN billing_customers bc
                    ON bc.user_id = s.user_id
                   AND bc.stripe_customer_id = e.stripe_customer_id
                  WHERE e.user_id = s.user_id
                    AND e.stripe_subscription_id = s.stripe_subscription_id
                    AND e.provider_status IN (
                        'canceled',
                        'incomplete_expired'
                    )
              )
          )
    ),
    (
        SELECT COUNT(*)
        FROM launch_payment_authorizations
        WHERE user_id = $1
          AND status IN ('reserved', 'coupon_created', 'submitted')
    ) + (
        SELECT COUNT(*)
        FROM commercial_referral_payment_authorizations
        WHERE user_id = $1
          AND status IN ('reserved', 'coupon_created', 'submitted')
    ),
    (
        SELECT COUNT(*)
        FROM owned_bookings
        WHERE recurring_series_id IS NOT NULL
          AND (
              status IN ('pending', 'confirmed', 'in_progress')
              OR (status = 'completed' AND closed_at IS NULL)
          )
    ),
    (
        SELECT COUNT(*)
        FROM company_seat_purchases
        WHERE user_id = $1
          AND status IN ('prepared', 'submitted', 'payment_pending')
    )
`

func ReadFinancialObligations(
	ctx context.Context,
	reader financialQueryReader,
	userID uint,
) (FinancialObligations, error) {
	var result FinancialObligations

	if reader == nil || userID == 0 {
		return result, ErrInvalidObligations
	}

	err := reader.QueryRowContext(
		ctx,
		financialObligationsQuery,
		userID,
	).Scan(
		&result.Existing.ConfirmedBookings,
		&result.Existing.OutstandingAgreements,
		&result.Existing.UnresolvedDisputes,
		&result.Existing.OutstandingPayments,
		&result.RenewableSubscriptions,
		&result.PendingPaymentAuthorizations,
		&result.OutstandingRecurringAppointments,
		&result.PendingSeatPurchases,
	)

	if err != nil {
		return FinancialObligations{}, err
	}

	if err := result.Validate(); err != nil {
		return FinancialObligations{}, err
	}

	return result, nil
}
