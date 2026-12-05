package billing

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/stripe/stripe-go/v86"
)

type launchRenewalRecoveryReader interface {
	GetLaunchRenewalReservation(
		context.Context,
		string,
	) (*launchRenewalReservation, error)
}

var _ launchRenewalRecoveryReader = (*SQLRepository)(nil)

func (r *SQLRepository) GetLaunchRenewalReservation(
	ctx context.Context,
	invoiceID string,
) (*launchRenewalReservation, error) {
	if !validLaunchStripeIdentifier(invoiceID, "in_") {
		return nil, ErrInvalidInput
	}

	var result launchRenewalReservation

	err := r.db.QueryRowContext(ctx, `
        SELECT
            request_id,
            user_id,
            plan_id,
            stripe_customer_id,
            stripe_price_id,
            stripe_product_id,
            base_amount_pence,
            discount_amount_pence,
            payable_amount_pence,
            authorized_at,
            discount_starts_at,
            discount_ends_at,
            stripe_invoice_id,
            stripe_subscription_id,
            COALESCE(stripe_coupon_id, ''),
            status
        FROM launch_payment_authorizations
        WHERE stripe_invoice_id = $1
          AND payment_kind = 'renewal'
    `, invoiceID).Scan(
		&result.RequestID,
		&result.UserID,
		&result.PlanID,
		&result.CustomerID,
		&result.PriceID,
		&result.ProductID,
		&result.BaseAmountPence,
		&result.DiscountAmountPence,
		&result.PayableAmountPence,
		&result.AuthorizedAt,
		&result.DiscountStartsAt,
		&result.DiscountEndsAt,
		&result.InvoiceID,
		&result.SubscriptionID,
		&result.CouponID,
		&result.Status,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrLaunchDiscountNotReady
	}

	if err != nil {
		return nil, err
	}

	return &result, nil
}

func verifyLaunchRenewalRecoveryBinding(
	reservation *launchRenewalReservation,
	requestID string,
	invoiceID string,
	productID string,
	authorization launchRenewalAuthorization,
) error {
	money := authorization.Decision.Authorization

	if reservation == nil ||
		!authorization.Decision.DiscountRequired ||
		money.DiscountEndsAt == nil ||
		reservation.RequestID != requestID ||
		reservation.InvoiceID != invoiceID ||
		reservation.ProductID != productID ||
		reservation.UserID != authorization.UserID ||
		reservation.PlanID != authorization.PlanID ||
		reservation.CustomerID != authorization.CustomerID ||
		reservation.SubscriptionID != authorization.SubscriptionID ||
		reservation.PriceID != authorization.PriceID ||
		reservation.BaseAmountPence != money.BaseAmountPence ||
		reservation.DiscountAmountPence != money.DiscountAmountPence ||
		reservation.PayableAmountPence != money.PayableAmountPence ||
		!reservation.DiscountEndsAt.Equal(*money.DiscountEndsAt) ||
		reservation.AuthorizedAt.IsZero() ||
		reservation.DiscountStartsAt.IsZero() ||
		reservation.AuthorizedAt.Before(reservation.DiscountStartsAt) ||
		!reservation.AuthorizedAt.Before(reservation.DiscountEndsAt) {
		return ErrWebhookInvalid
	}

	switch reservation.Status {
	case "reserved":
		if reservation.CouponID != "" {
			return ErrWebhookInvalid
		}
	case "coupon_created", "submitted", "paid":
		if reservation.CouponID == "" {
			return ErrWebhookInvalid
		}
	default:
		return ErrLaunchDiscountNotReady
	}

	return nil
}

type launchRenewalRecoveryAction string

const (
	launchRenewalResumeCoupon launchRenewalRecoveryAction = "resume_coupon"

	launchRenewalApplyCoupon launchRenewalRecoveryAction = "apply_coupon"

	launchRenewalPersistSubmission launchRenewalRecoveryAction = "persist_submission"

	launchRenewalReleaseCollection launchRenewalRecoveryAction = "release_collection"

	launchRenewalAwaitPayment launchRenewalRecoveryAction = "await_payment"

	launchRenewalAlreadyPaid launchRenewalRecoveryAction = "already_paid"
)

func resolveLaunchRenewalRecoveryAction(
	reservation *launchRenewalReservation,
	invoice *stripe.Invoice,
	authorization launchRenewalAuthorization,
	now time.Time,
) (launchRenewalRecoveryAction, error) {
	if reservation == nil ||
		invoice == nil ||
		now.IsZero() ||
		invoice.ID != reservation.InvoiceID ||
		invoice.Customer == nil ||
		invoice.Customer.ID != reservation.CustomerID ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID != reservation.SubscriptionID ||
		string(invoice.BillingReason) != "subscription_cycle" ||
		string(invoice.Currency) != "gbp" {
		return "", ErrWebhookInvalid
	}

	if err := verifyLaunchRenewalRecoveryBinding(
		reservation,
		reservation.RequestID,
		invoice.ID,
		reservation.ProductID,
		authorization,
	); err != nil {
		return "", err
	}

	if reservation.Status == "paid" {
		if string(invoice.Status) != "paid" ||
			invoice.Metadata["launch_request_id"] != reservation.RequestID ||
			invoice.Total != reservation.PayableAmountPence ||
			invoice.AmountPaid != reservation.PayableAmountPence {
			return "", ErrWebhookInvalid
		}

		return launchRenewalAlreadyPaid, nil
	}

	// Do not initiate another external payment operation
	// after the promotional deadline.
	if !now.Before(reservation.DiscountEndsAt) {
		return "", ErrLaunchDiscountNotReady
	}

	switch string(invoice.Status) {
	case "paid", "open":
		if reservation.Status != "submitted" ||
			invoice.Metadata["launch_request_id"] != reservation.RequestID ||
			invoice.Total != reservation.PayableAmountPence ||
			invoice.Subtotal != reservation.BaseAmountPence {
			return "", ErrWebhookInvalid
		}

		// The paid webhook remains responsible for
		// granting subscription access.
		return launchRenewalAwaitPayment, nil

	case "draft":
		// Continue below.

	default:
		return "", ErrLaunchDiscountNotReady
	}

	if len(invoice.Discounts) == 0 &&
		len(invoice.TotalDiscountAmounts) == 0 {
		if invoice.Metadata["launch_request_id"] != "" ||
			invoice.Total != reservation.BaseAmountPence ||
			invoice.Subtotal != reservation.BaseAmountPence {
			return "", ErrWebhookInvalid
		}

		switch reservation.Status {
		case "reserved":
			return launchRenewalResumeCoupon, nil

		case "coupon_created":
			if invoice.AutoAdvance {
				return "", ErrWebhookInvalid
			}

			return launchRenewalApplyCoupon, nil

		default:
			return "", ErrWebhookInvalid
		}
	}

	if reservation.Status != "coupon_created" &&
		reservation.Status != "submitted" {
		return "", ErrWebhookInvalid
	}

	// Verify the existing discount using the same strict
	// evidence checks used for the original invoice update.
	comparable := *invoice
	comparable.AutoAdvance = false

	if err := verifyLaunchRenewalUpdatedInvoice(
		&comparable,
		reservation.InvoiceID,
		reservation.CouponID,
		reservation.RequestID,
		authorization,
	); err != nil {
		return "", err
	}

	if reservation.Status == "coupon_created" {
		if invoice.AutoAdvance {
			return "", ErrWebhookInvalid
		}

		return launchRenewalPersistSubmission, nil
	}

	if invoice.AutoAdvance {
		return launchRenewalAwaitPayment, nil
	}

	return launchRenewalReleaseCollection, nil
}
