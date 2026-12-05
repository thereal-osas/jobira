package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type launchRenewalAuthorization struct {
	UserID         uint
	PlanID         uint
	CustomerID     string
	SubscriptionID string
	PriceID        string
	Decision       launchRenewalDecision
}

type launchRenewalAuthorizationReader interface {
	GetLaunchRenewalAuthorization(
		context.Context,
		string,
		string,
		time.Time,
	) (launchRenewalAuthorization, error)
}

var _ launchRenewalAuthorizationReader = (*SQLRepository)(nil)

func (r *SQLRepository) GetLaunchRenewalAuthorization(
	ctx context.Context,
	customerID string,
	subscriptionID string,
	invoiceAt time.Time,
) (launchRenewalAuthorization, error) {
	var result launchRenewalAuthorization

	if !validLaunchStripeIdentifier(customerID, "cus_") ||
		!validLaunchStripeIdentifier(subscriptionID, "sub_") ||
		invoiceAt.IsZero() {
		return result, ErrInvalidInput
	}

	var enabled bool
	var launchStart sql.NullTime
	var interval string
	var tier string
	var amount int64
	var accountActive bool
	var planAvailable bool
	var cancellationEffective bool

	err := r.db.QueryRowContext(ctx, `
        SELECT
            u.id,
            sp.id,
            bc.stripe_customer_id,
            us.stripe_subscription_id,
            COALESCE(sp.stripe_price_id, ''),
            COALESCE(pas.launch_grace_enabled, false),
            pas.launch_grace_started_at AT TIME ZONE 'UTC',
            sp.billing_interval,
            sp.subscription_tier,
            sp.price_pence,
            u.account_status = 'active',
            sp.is_active,
            (
                us.status NOT IN ('active', 'past_due')
                OR (
                    us.cancel_at IS NOT NULL
                    AND us.cancel_at <= $3
                )
            )
        FROM user_subscriptions us
        JOIN users u
          ON u.id = us.user_id
        JOIN subscription_plans sp
          ON sp.id = us.plan_id
        JOIN billing_customers bc
          ON bc.user_id = u.id
        LEFT JOIN LATERAL (
            SELECT
                launch_grace_enabled,
                launch_grace_started_at
            FROM platform_access_settings
            ORDER BY id DESC
            LIMIT 1
        ) pas ON true
        WHERE bc.stripe_customer_id = $1
          AND us.stripe_subscription_id = $2
          AND sp.role_type = u.role
          AND sp.plan_type = u.account_family
          AND sp.subscription_tier IN (
              'standard', 'premium'
          )
    `,
		customerID,
		subscriptionID,
		invoiceAt.UTC(),
	).Scan(
		&result.UserID,
		&result.PlanID,
		&result.CustomerID,
		&result.SubscriptionID,
		&result.PriceID,
		&enabled,
		&launchStart,
		&interval,
		&tier,
		&amount,
		&accountActive,
		&planAvailable,
		&cancellationEffective,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return result, ErrSubscriptionNotFound
	}

	if err != nil {
		return result, err
	}

	if !validLaunchStripeIdentifier(
		result.PriceID, "price_",
	) {
		return result, ErrInvalidInput
	}

	if enabled && !launchStart.Valid {
		return result, ErrInvalidInput
	}

	decision, err := resolveLaunchRenewalDecision(
		enabled,
		launchStart.Time,
		invoiceAt.UTC(),
		interval,
		tier,
		"gbp",
		amount,
		accountActive,
		planAvailable,
		cancellationEffective,
	)

	if err != nil {
		return result, err
	}

	result.Decision = decision

	return result, nil
}

func buildLaunchRenewalInvoiceUpdate(
	invoice *stripe.Invoice,
	authorization launchRenewalAuthorization,
	couponID string,
	requestID string,
	now time.Time,
) (*stripe.InvoiceParams, error) {
	decision := authorization.Decision
	money := decision.Authorization

	if invoice == nil ||
		!validLaunchStripeIdentifier(invoice.ID, "in_") ||
		invoice.Customer == nil ||
		invoice.Customer.ID != authorization.CustomerID ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID != authorization.SubscriptionID ||
		string(invoice.Status) != "draft" ||
		string(invoice.BillingReason) != "subscription_cycle" ||
		string(invoice.Currency) != "gbp" ||
		invoice.Created <= 0 ||
		!decision.DiscountRequired ||
		money.DiscountEndsAt == nil ||
		now.IsZero() ||
		!now.Before(*money.DiscountEndsAt) ||
		!time.Unix(invoice.Created, 0).Before(*money.DiscountEndsAt) ||
		now.Before(time.Unix(invoice.Created, 0)) ||
		money.BaseAmountPence <= 0 ||
		money.BaseAmountPence > 2147483647 ||
		money.DiscountAmountPence <= 0 ||
		money.DiscountAmountPence !=
			(money.BaseAmountPence*20+50)/100 ||
		money.PayableAmountPence <= 0 ||
		money.PayableAmountPence !=
			money.BaseAmountPence-money.DiscountAmountPence ||
		invoice.Subtotal != money.BaseAmountPence ||
		invoice.Total != money.BaseAmountPence ||
		invoice.StartingBalance != 0 ||
		invoice.EndingBalance != 0 ||
		invoice.AmountShipping != 0 ||
		invoice.AmountPaid != 0 ||
		len(invoice.Discounts) != 0 ||
		len(invoice.TotalDiscountAmounts) != 0 ||
		len(invoice.TotalPretaxCreditAmounts) != 0 ||
		invoice.Lines == nil ||
		invoice.Lines.HasMore ||
		len(invoice.Lines.Data) != 1 ||
		couponID == "" ||
		requestID == "" ||
		len(requestID) > 200 {
		return nil, ErrWebhookInvalid
	}

	line := invoice.Lines.Data[0]

	if line == nil ||
		line.Invoice != invoice.ID ||
		line.Quantity != 1 ||
		line.Amount != money.BaseAmountPence ||
		line.Subtotal != money.BaseAmountPence ||
		string(line.Currency) != "gbp" ||
		len(line.DiscountAmounts) != 0 ||
		len(line.PretaxCreditAmounts) != 0 {
		return nil, ErrWebhookInvalid
	}

	for _, tax := range invoice.TotalTaxes {
		if tax == nil || tax.Amount != 0 {
			return nil, ErrWebhookInvalid
		}
	}

	params := &stripe.InvoiceParams{
		AutoAdvance: stripe.Bool(false),
		Discounts: []*stripe.InvoiceDiscountParams{
			{
				Coupon: stripe.String(couponID),
			},
		},
		Metadata: map[string]string{
			"launch_request_id": requestID,
		},
	}

	params.SetIdempotencyKey(
		"jobira-launch-renewal-" + requestID,
	)

	params.AddExpand("discounts")

	return params, nil
}
