package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

// Release only after payment authorization, refunds and
// end-to-end referral lifecycle validation are complete.
const commercialReferralBillingReleased = false

var errCommercialReferralBillingNotReady = errors.New(
	"commercial referral billing is not released",
)

type commercialReferralPaymentOwner struct {
	UserID          uint
	PlanID          uint
	AccountFamily   string
	BillingInterval string
	PriceID         string
	LaunchStart     time.Time
	LaunchEnabled   bool
}

type commercialReferralBillingRepository interface {
	GetCommercialReferralPaymentOwner(
		context.Context,
		string,
		string,
		string,
	) (commercialReferralPaymentOwner, error)

	ProcessCommercialReferralBillingPayment(
		context.Context,
		referrals.CommercialBillingPayment,
	) error
}

var _ commercialReferralBillingRepository = (*SQLRepository)(nil)

func (r *SQLRepository) GetCommercialReferralPaymentOwner(
	ctx context.Context,
	customerID string,
	subscriptionID string,
	priceID string,
) (commercialReferralPaymentOwner, error) {
	var owner commercialReferralPaymentOwner
	var launchStart sql.NullTime

	if !validLaunchStripeIdentifier(customerID, "cus_") ||
		!validLaunchStripeIdentifier(subscriptionID, "sub_") ||
		!validLaunchStripeIdentifier(priceID, "price_") {
		return owner, ErrWebhookInvalid
	}

	err := r.db.QueryRowContext(ctx, `
        SELECT
            u.id,
            sp.id,
            u.account_family,
            sp.billing_interval,
            sp.stripe_price_id,
            COALESCE(pas.launch_grace_enabled, false),
            pas.launch_grace_started_at
        FROM billing_customers bc
        JOIN users u
          ON u.id = bc.user_id
        JOIN subscription_plans sp
          ON sp.stripe_price_id = $3
         AND sp.plan_type = u.account_family
         AND sp.role_type = u.role
        LEFT JOIN LATERAL (
            SELECT
                launch_grace_enabled,
                launch_grace_started_at
            FROM platform_access_settings
            ORDER BY id DESC
            LIMIT 1
        ) pas ON TRUE
        WHERE bc.stripe_customer_id = $1
          AND u.account_status = 'active'
          AND sp.subscription_tier IN ('standard', 'premium')
          AND sp.billing_interval IN ('monthly', 'annual')
          AND (
              EXISTS (
                  SELECT 1
                  FROM user_subscriptions us
                  WHERE us.user_id = u.id
                    AND us.plan_id = sp.id
                    AND us.stripe_subscription_id = $2
              )
              OR EXISTS (
                  SELECT 1
                  FROM billing_checkout_sessions cs
                  WHERE cs.user_id = u.id
                    AND cs.plan_id = sp.id
                    AND cs.stripe_customer_id = $1
                    AND cs.stripe_subscription_id = $2
                    AND cs.purchase_stripe_price_id = $3
                    AND cs.status = 'completed'
              )
          )
    `, customerID, subscriptionID, priceID).Scan(
		&owner.UserID,
		&owner.PlanID,
		&owner.AccountFamily,
		&owner.BillingInterval,
		&owner.PriceID,
		&owner.LaunchEnabled,
		&launchStart,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return owner, ErrWebhookInvalid
	}

	if err != nil {
		return owner, err
	}

	owner.LaunchStart = launchStart.Time.UTC()

	return owner, nil
}

func (r *SQLRepository) ProcessCommercialReferralBillingPayment(
	ctx context.Context,
	request referrals.CommercialBillingPayment,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	repository := referrals.NewSQLRepository(r.db)

	_, err := repository.ProcessVerifiedBillingPayment(
		ctx, request,
	)

	return err
}

type commercialPaidInvoiceHistoryEntry struct {
	InvoiceID       string
	CustomerID      string
	SubscriptionID  string
	Currency        string
	BillingReason   string
	Paid            bool
	AmountPaidPence int64
	PaidAt          time.Time
}

func commercialPaidInvoiceHistoryEvidence(
	invoice *stripe.Invoice,
) commercialPaidInvoiceHistoryEntry {
	var entry commercialPaidInvoiceHistoryEntry

	if invoice == nil {
		return entry
	}

	entry.InvoiceID = invoice.ID
	entry.Currency = string(invoice.Currency)
	entry.BillingReason = string(invoice.BillingReason)
	entry.Paid = string(invoice.Status) == "paid"
	entry.AmountPaidPence = invoice.AmountPaid

	if invoice.Customer != nil {
		entry.CustomerID = invoice.Customer.ID
	}

	if invoice.Parent != nil &&
		invoice.Parent.SubscriptionDetails != nil &&
		invoice.Parent.SubscriptionDetails.Subscription != nil {
		entry.SubscriptionID =
			invoice.Parent.SubscriptionDetails.Subscription.ID
	}

	if invoice.StatusTransitions != nil &&
		invoice.StatusTransitions.PaidAt > 0 {
		entry.PaidAt = time.Unix(
			invoice.StatusTransitions.PaidAt, 0,
		).UTC()
	}

	return entry
}

func selectCommercialFirstPaidInvoice(
	customerID string,
	entries []commercialPaidInvoiceHistoryEntry,
	now time.Time,
) (string, error) {
	if !validLaunchStripeIdentifier(customerID, "cus_") ||
		now.IsZero() {
		return "", ErrWebhookInvalid
	}

	var first commercialPaidInvoiceHistoryEntry
	seen := make(map[string]commercialPaidInvoiceHistoryEntry)

	for _, entry := range entries {
		if entry.CustomerID != customerID ||
			!validLaunchStripeIdentifier(entry.InvoiceID, "in_") {
			return "", ErrWebhookInvalid
		}

		if previous, exists := seen[entry.InvoiceID]; exists {
			if previous != entry {
				return "", ErrWebhookInvalid
			}

			continue
		}

		seen[entry.InvoiceID] = entry

		// Free trials, zero-value invoices and unpaid invoices
		// do not establish a successful paid subscription.
		if !entry.Paid || entry.AmountPaidPence <= 0 {
			continue
		}

		// Ignore non-subscription purchases.
		if entry.SubscriptionID == "" {
			continue
		}

		if !validLaunchStripeIdentifier(
			entry.SubscriptionID, "sub_",
		) ||
			entry.PaidAt.IsZero() ||
			entry.PaidAt.After(now) {
			return "", ErrWebhookInvalid
		}

		// Historical positive subscription payments remain
		// relevant even if their currency or plan has changed.
		if first.InvoiceID == "" ||
			entry.PaidAt.Before(first.PaidAt) {
			first = entry
			continue
		}

		// Stripe timestamps have second-level precision.
		// Ambiguous first-payment ordering fails closed.
		if entry.PaidAt.Equal(first.PaidAt) &&
			entry.InvoiceID != first.InvoiceID {
			return "", ErrWebhookInvalid
		}
	}

	if first.InvoiceID == "" {
		return "", ErrWebhookInvalid
	}

	return first.InvoiceID, nil
}

func retrieveCommercialFirstPaidInvoice(
	ctx context.Context,
	customerID string,
	currentInvoiceID string,
) (string, error) {
	if !commercialReferralBillingReleased {
		return "", errCommercialReferralBillingNotReady
	}

	if !validLaunchStripeIdentifier(customerID, "cus_") ||
		!validLaunchStripeIdentifier(currentInvoiceID, "in_") {
		return "", ErrWebhookInvalid
	}

	params := &stripe.InvoiceListParams{
		Customer: stripe.String(customerID),
		Status:   stripe.String("paid"),
	}

	params.Context = ctx
	params.Limit = stripe.Int64(100)

	iterator := stripeinvoice.List(params)

	entries := make([]commercialPaidInvoiceHistoryEntry, 0)
	foundCurrent := false

	for iterator.Next() {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		entry := commercialPaidInvoiceHistoryEvidence(
			iterator.Invoice(),
		)

		if entry.InvoiceID == currentInvoiceID &&
			entry.Paid &&
			entry.AmountPaidPence > 0 &&
			entry.SubscriptionID != "" {
			foundCurrent = true
		}

		entries = append(entries, entry)
	}

	if err := iterator.Err(); err != nil {
		return "", err
	}

	if !foundCurrent {
		return "", ErrWebhookInvalid
	}

	return selectCommercialFirstPaidInvoice(
		customerID,
		entries,
		time.Now().UTC(),
	)
}
