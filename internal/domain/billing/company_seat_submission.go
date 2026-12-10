package billing

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"time"

	"github.com/stripe/stripe-go/v86"
	stripesubscription "github.com/stripe/stripe-go/v86/subscription"
)

var companySeatRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{16,128}$`)

type companySeatPurchaseRecord struct {
	RequestID   string
	Preparation companySeatPurchasePreparation
	ProrationAt time.Time
}

func companySeatSubmissionParams(
	ctx context.Context,
	record *companySeatPurchaseRecord,
) (*stripe.SubscriptionParams, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if record == nil ||
		!companySeatRequestIDPattern.MatchString(record.RequestID) {
		return nil, ErrInvalidInput
	}

	p := record.Preparation

	amount, valid := companySeatPricePence(p.Interval)

	if !valid ||
		p.UnitAmountPence != amount ||
		p.UserID == 0 ||
		p.PlanID == 0 ||
		p.CustomerID == "" ||
		p.SubscriptionID == "" ||
		p.SeatPriceID == "" ||
		p.CurrentQuantity < 0 ||
		p.RequestedQuantity <= p.CurrentQuantity ||
		p.RequestedQuantity > 2147483643 ||
		record.ProrationAt.IsZero() ||
		!record.ProrationAt.Before(p.PeriodEnd) {
		return nil, ErrInvalidInput
	}

	if (p.CurrentQuantity == 0 && p.SeatItemID != "") ||
		(p.CurrentQuantity > 0 && p.SeatItemID == "") {
		return nil, ErrCompanySeatPurchaseConflict
	}

	item := &stripe.SubscriptionItemsParams{
		Quantity: stripe.Int64(p.RequestedQuantity),
	}

	if p.CurrentQuantity == 0 {
		item.Price = stripe.String(p.SeatPriceID)
	} else {
		item.ID = stripe.String(p.SeatItemID)
	}

	params := &stripe.SubscriptionParams{
		Items:             []*stripe.SubscriptionItemsParams{item},
		PaymentBehavior:   stripe.String("pending_if_incomplete"),
		ProrationBehavior: stripe.String("always_invoice"),
		ProrationDate:     stripe.Int64(record.ProrationAt.Unix()),
	}

	params.Context = ctx

	params.SetIdempotencyKey(
		"jobira-company-seat-" + record.RequestID,
	)

	return params, nil
}

func (r *SQLRepository) ReserveCompanySeatPurchase(
	ctx context.Context,
	record *companySeatPurchaseRecord,
) error {
	if _, err := companySeatSubmissionParams(
		ctx, record,
	); err != nil {
		return err
	}

	p := record.Preparation

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}

	defer tx.Rollback()

	var lockedUser uint

	err = tx.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE id = $1
          AND role = 'company'
          AND account_family = 'company'
          AND account_status = 'active'
        FOR UPDATE
    `, p.UserID).Scan(&lockedUser)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrCompanySeatPurchaseForbidden
	}

	if err != nil {
		return err
	}

	var eligible bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM user_subscriptions us
            JOIN subscription_plans sp
              ON sp.id = us.plan_id
            JOIN billing_customers bc
              ON bc.user_id = us.user_id
            JOIN company_seat_prices csp
              ON csp.billing_interval = sp.billing_interval
            WHERE us.user_id = $1
              AND sp.id = $2
              AND bc.stripe_customer_id = $3
              AND us.stripe_subscription_id = $4
              AND csp.stripe_price_id = $5
              AND csp.billing_interval = $6
              AND csp.amount_pence = $7
              AND us.current_period_end = $8
              AND us.current_period_end > NOW()
              AND us.status = 'active'
              AND us.cancel_at IS NULL
              AND sp.plan_type = 'company'
              AND sp.subscription_tier IN ('standard','premium')
              AND sp.is_active = true
              AND csp.is_active = true
              AND csp.currency = 'gbp'
              AND EXISTS (
                  SELECT 1
                  FROM companies c
                  JOIN company_members cm
                    ON cm.company_id = c.id
                   AND cm.user_id = c.owner_id
                  WHERE c.owner_id = us.user_id
                    AND c.account_type = 'company'
                    AND cm.role = 'owner'
                    AND cm.status = 'active'
              )
        )
    `,
		p.UserID,
		p.PlanID,
		p.CustomerID,
		p.SubscriptionID,
		p.SeatPriceID,
		p.Interval,
		p.UnitAmountPence,
		p.PeriodEnd,
	).Scan(&eligible)

	if err != nil {
		return err
	}

	if !eligible {
		return ErrCompanySeatPurchaseForbidden
	}

	var paidQuantity int64

	err = tx.QueryRowContext(ctx, `
        SELECT COALESCE((
            SELECT quantity
            FROM company_paid_seat_entitlements
            WHERE user_id = $1
              AND plan_id = $2
              AND stripe_subscription_id = $3
              AND stripe_price_id = $4
              AND paid_period_end = $5
              AND paid_period_end > NOW()
        ), 0)
    `,
		p.UserID,
		p.PlanID,
		p.SubscriptionID,
		p.SeatPriceID,
		p.PeriodEnd,
	).Scan(&paidQuantity)

	if err != nil {
		return err
	}

	if paidQuantity != p.CurrentQuantity {
		return ErrCompanySeatPurchaseConflict
	}

	result, err := tx.ExecContext(ctx, `
        INSERT INTO company_seat_purchases (
            request_id,
            user_id,
            plan_id,
            stripe_customer_id,
            stripe_subscription_id,
            stripe_subscription_item_id,
            stripe_price_id,
            billing_interval,
            previous_quantity,
            requested_quantity,
            unit_amount_pence,
            paid_period_end,
            proration_at
        )
        VALUES (
            $1,$2,$3,$4,$5,$6,$7,
            $8,$9,$10,$11,$12,$13
        )
        ON CONFLICT DO NOTHING
    `,
		record.RequestID,
		p.UserID,
		p.PlanID,
		p.CustomerID,
		p.SubscriptionID,
		p.SeatItemID,
		p.SeatPriceID,
		p.Interval,
		p.CurrentQuantity,
		p.RequestedQuantity,
		p.UnitAmountPence,
		p.PeriodEnd,
		record.ProrationAt,
	)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected != 1 {
		return ErrCompanySeatPurchaseConflict
	}

	return tx.Commit()
}

type companySeatStripeUpdater func(
	string,
	*stripe.SubscriptionParams,
) (*stripe.Subscription, error)

func submitCompanySeatPurchase(
	ctx context.Context,
	record *companySeatPurchaseRecord,
	update companySeatStripeUpdater,
) (*stripe.Subscription, error) {
	params, err := companySeatSubmissionParams(ctx, record)

	if err != nil {
		return nil, err
	}

	if update == nil {
		return nil, ErrCompanySeatPurchaseConflict
	}

	result, err := update(
		record.Preparation.SubscriptionID,
		params,
	)

	if err != nil {
		return nil, err
	}

	if result == nil ||
		result.ID != record.Preparation.SubscriptionID ||
		result.Customer == nil ||
		result.Customer.ID != record.Preparation.CustomerID ||
		result.LatestInvoice == nil ||
		result.LatestInvoice.ID == "" {
		return nil, ErrCompanySeatPurchaseConflict
	}

	return result, nil
}

func stripeCompanySeatUpdate(
	id string,
	params *stripe.SubscriptionParams,
) (*stripe.Subscription, error) {
	return stripesubscription.Update(id, params)
}
