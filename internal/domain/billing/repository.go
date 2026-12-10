package billing

import (
	"context"
	"time"
)

type Repository interface {
	GetPlanByID(ctx context.Context, planID uint) (*BillingPlan, error)
	GetPlanByStripePriceID(ctx context.Context, stripePriceID string) (*BillingPlan, error)
	ReconcileUserSubscriptionByStripeIDs(ctx context.Context, stripeCustomerID string, stripeSubscriptionID string, status string, cancelAt *time.Time, planID uint) error
	UpdateUserSubscriptionPlanByStripeIDs(ctx context.Context, stripeCustomerID string, stripeSubscriptionID string, planID uint) error
	GetUserEmail(ctx context.Context, userID uint) (string, error)
	GetStripeCustomerID(ctx context.Context, userID uint) (string, error)
	UpsertBillingCustomer(ctx context.Context, userID uint, email string, stripeCustomerID string) error
	SaveCheckoutSession(ctx context.Context, record *CheckoutSessionRecord) error
	GetCheckoutSessionByStripeSessionID(ctx context.Context, stripeSessionID string) (*CheckoutSessionRecord, error)
	MarkCheckoutSessionComplete(ctx context.Context, stripeSessionID string, stripeCustomerID string, stripeSubscriptionID string) (bool, error)
	MarkCheckoutSessionExpired(ctx context.Context, stripeSessionID string) error
	ActivateUserSubscription(ctx context.Context, userID uint, planID uint, stripeSubscriptionID string, periodStart time.Time, periodEnd time.Time) error
	ReplaceUserSubscriptionFromCheckout(ctx context.Context, userID uint, planID uint, stripeSubscriptionID string, periodStart time.Time, periodEnd time.Time) error
	GetCheckoutSessionBySubscriptionID(ctx context.Context, stripeSubscriptionID string) (*CheckoutSessionRecord, error)
	GetCheckoutSessionByCustomerID(ctx context.Context, stripeCustomerID string) (*CheckoutSessionRecord, error)
	UpdateUserSubscriptionStatusByStripeIDs(ctx context.Context, stripeCustomerID string, stripeSubscriptionID string, status string) error
	UpdateUserSubscriptionCancellationByStripeIDs(ctx context.Context, stripeCustomerID string, stripeSubscriptionID string, status string, cancelAt *time.Time) error
	UpdateUserSubscriptionRenewalByStripeIDs(ctx context.Context, stripeCustomerID string, stripeSubscriptionID string, periodStart time.Time, periodEnd time.Time) error

	UpdateUserSubscriptionStatusByCustomer(ctx context.Context, stripeCustomerID string, status string) error
	UpdateUserSubscriptionRenewalByCustomer(ctx context.Context, stripeCustomerID string, stripeSubscriptionID string, periodStart time.Time, periodEnd time.Time) error
	GetPromoCode(ctx context.Context, code string) (*PromoCode, error)
	IsWebhookEventProcessed(ctx context.Context, eventID string) (bool, error)
	MarkWebhookEventProcessed(ctx context.Context, eventID string, eventType string) error
	IncrementPromoUse(ctx context.Context, code string) error
}
