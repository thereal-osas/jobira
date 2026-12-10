package billing

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"
)

var ErrCompanySeatPurchaseForbidden = errors.New(
	"company seat purchase is not available for this account",
)

var ErrCompanySeatPurchaseConflict = errors.New(
	"company seat purchase conflicts with the current subscription",
)

type companySeatPurchaseAccount struct {
	UserID         uint
	PlanID         uint
	CustomerID     string
	SubscriptionID string
	BasePriceID    string
	PeriodEnd      time.Time
}

type companySeatPurchaseAccountReader interface {
	GetCompanySeatPurchaseAccount(
		context.Context,
		uint,
	) (*companySeatPurchaseAccount, error)
}

type CompanySeatPurchaseRequest struct {
	Quantity int64 `json:"quantity"`
}

type companySeatPurchasePreparation struct {
	UserID            uint
	PlanID            uint
	CustomerID        string
	SubscriptionID    string
	SeatItemID        string
	SeatPriceID       string
	Interval          string
	CurrentQuantity   int64
	RequestedQuantity int64
	UnitAmountPence   int
	PeriodEnd         time.Time
}

func (r *SQLRepository) GetCompanySeatPurchaseAccount(
	ctx context.Context,
	userID uint,
) (*companySeatPurchaseAccount, error) {
	if userID == 0 {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	rows, err := r.db.QueryContext(ctx, `
        SELECT
            u.id,
            sp.id,
            bc.stripe_customer_id,
            us.stripe_subscription_id,
            sp.stripe_price_id,
            us.current_period_end
        FROM users u
        JOIN billing_customers bc
          ON bc.user_id = u.id
        JOIN user_subscriptions us
          ON us.user_id = u.id
        JOIN subscription_plans sp
          ON sp.id = us.plan_id
        WHERE u.id = $1
          AND u.role = 'company'
          AND u.account_family = 'company'
          AND u.account_status = 'active'
          AND us.status = 'active'
          AND us.current_period_end > NOW()
          AND us.cancel_at IS NULL
          AND sp.plan_type = 'company'
          AND sp.subscription_tier IN ('standard', 'premium')
          AND sp.is_active = true
          AND EXISTS (
              SELECT 1
              FROM companies c
              JOIN company_members cm
                ON cm.company_id = c.id
               AND cm.user_id = u.id
              WHERE c.owner_id = u.id
                AND c.account_type = 'company'
                AND cm.role = 'owner'
                AND cm.status = 'active'
          )
    `, userID)

	if err != nil {
		return nil, err
	}

	defer rows.Close()

	if !rows.Next() {
		if err := rows.Err(); err != nil {
			return nil, err
		}

		return nil, ErrCompanySeatPurchaseForbidden
	}

	var account companySeatPurchaseAccount

	if err := rows.Scan(
		&account.UserID,
		&account.PlanID,
		&account.CustomerID,
		&account.SubscriptionID,
		&account.BasePriceID,
		&account.PeriodEnd,
	); err != nil {
		return nil, err
	}

	if rows.Next() {
		return nil, ErrCompanySeatPurchaseConflict
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	if account.UserID != userID ||
		account.PlanID == 0 ||
		strings.TrimSpace(account.CustomerID) == "" ||
		strings.TrimSpace(account.SubscriptionID) == "" ||
		strings.TrimSpace(account.BasePriceID) == "" {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	return &account, nil
}

func prepareCompanySeatPurchase(
	account *companySeatPurchaseAccount,
	plan *companySeatBillingPlan,
	subscription *stripe.Subscription,
	resolved *resolvedCompanySeatItems,
	requestedQuantity int64,
	now time.Time,
) (*companySeatPurchasePreparation, error) {
	if requestedQuantity <= 0 ||
		requestedQuantity > 2147483643 {
		return nil, ErrInvalidInput
	}

	if account == nil ||
		plan == nil ||
		subscription == nil ||
		resolved == nil ||
		account.UserID == 0 ||
		account.PlanID == 0 ||
		account.PlanID != plan.PlanID ||
		account.PlanID != resolved.PlanID ||
		account.BasePriceID != plan.BasePriceID ||
		account.BasePriceID != resolved.BasePriceID ||
		plan.Family != "company" ||
		(plan.Tier != "standard" && plan.Tier != "premium") {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	if strings.TrimSpace(account.CustomerID) == "" ||
		strings.TrimSpace(account.SubscriptionID) == "" ||
		subscription.ID != account.SubscriptionID ||
		subscription.Customer == nil ||
		subscription.Customer.ID != account.CustomerID ||
		subscription.Status != stripe.SubscriptionStatusActive ||
		subscription.CancelAtPeriodEnd ||
		subscription.CancelAt > 0 ||
		subscription.PendingUpdate != nil {
		return nil, ErrCompanySeatPurchaseConflict
	}

	start, end, err := subscriptionPeriod(subscription)

	if err != nil {
		return nil, err
	}

	if start.After(now) ||
		!end.After(now) ||
		!end.Equal(account.PeriodEnd) {
		return nil, ErrCompanySeatPurchaseConflict
	}

	expectedAmount, valid := companySeatPricePence(
		plan.Interval,
	)

	if !valid ||
		resolved.Interval != plan.Interval ||
		!plan.SeatPriceActive ||
		strings.TrimSpace(plan.SeatPriceID) == "" ||
		plan.SeatPriceID == plan.BasePriceID ||
		plan.SeatAmountPence != expectedAmount ||
		plan.SeatCurrency != "gbp" {
		return nil, ErrInvalidCompanySeatItems
	}

	if resolved.Quantity < 0 ||
		requestedQuantity <= resolved.Quantity {
		return nil, ErrCompanySeatPurchaseConflict
	}

	if resolved.Quantity > 0 &&
		(resolved.SeatPriceID != plan.SeatPriceID ||
			strings.TrimSpace(resolved.SeatItemID) == "") {
		return nil, ErrInvalidCompanySeatItems
	}

	return &companySeatPurchasePreparation{
		UserID:            account.UserID,
		PlanID:            account.PlanID,
		CustomerID:        account.CustomerID,
		SubscriptionID:    account.SubscriptionID,
		SeatItemID:        resolved.SeatItemID,
		SeatPriceID:       plan.SeatPriceID,
		Interval:          plan.Interval,
		CurrentQuantity:   resolved.Quantity,
		RequestedQuantity: requestedQuantity,
		UnitAmountPence:   expectedAmount,
		PeriodEnd:         end,
	}, nil
}

func (s *Service) prepareCompanySeatPurchase(
	ctx context.Context,
	userID uint,
	req CompanySeatPurchaseRequest,
) (*companySeatPurchasePreparation, error) {
	if userID == 0 ||
		req.Quantity <= 0 ||
		req.Quantity > 2147483643 {
		return nil, ErrInvalidInput
	}

	reader, ok := s.repo.(companySeatPurchaseAccountReader)

	if !ok {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	account, err := reader.GetCompanySeatPurchaseAccount(
		ctx, userID,
	)

	if err != nil {
		return nil, err
	}

	if account == nil || account.UserID != userID {
		return nil, ErrCompanySeatPurchaseForbidden
	}

	lookup, err := companySeatCatalogueLookup(s.repo)

	if err != nil {
		return nil, err
	}

	plan, err := lookup(ctx, account.BasePriceID)

	if err != nil {
		return nil, err
	}

	if s.subscriptionRetriever == nil {
		return nil, ErrCompanySeatPurchaseConflict
	}

	subscription, err := s.subscriptionRetriever.Get(
		account.SubscriptionID,
	)

	if err != nil {
		return nil, err
	}

	resolved, err := resolveCompanySeatSubscription(
		ctx, subscription, lookup,
	)

	if err != nil {
		return nil, err
	}

	return prepareCompanySeatPurchase(
		account,
		plan,
		subscription,
		resolved,
		req.Quantity,
		time.Now().UTC(),
	)
}

var _ companySeatPurchaseAccountReader = (*SQLRepository)(nil)
