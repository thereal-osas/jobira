package billing

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripesession "github.com/stripe/stripe-go/v86/checkout/session"
	stripesubscription "github.com/stripe/stripe-go/v86/subscription"
)

type commercialReferralAuthorizationReader interface {
	GetCommercialReferralInvoiceAuthorization(
		context.Context,
		string,
	) (*referrals.CommercialPaymentAuthorization, error)
}

var _ commercialReferralAuthorizationReader = (*SQLRepository)(nil)

func (r *SQLRepository) GetCommercialReferralInvoiceAuthorization(
	ctx context.Context,
	couponID string,
) (*referrals.CommercialPaymentAuthorization, error) {
	if !commercialReferralBillingReleased {
		return nil, errCommercialReferralBillingNotReady
	}

	if !validLaunchStripeIdentifier(couponID, "coupon_") {
		return nil, ErrWebhookInvalid
	}

	var result referrals.CommercialPaymentAuthorization

	err := r.db.QueryRowContext(ctx, `
        SELECT
            request_id,
            reward_id,
            user_id,
            plan_id,
            authorization_kind,
            stripe_customer_id,
            stripe_price_id,
            stripe_product_id,
            COALESCE(stripe_subscription_id,''),
            COALESCE(stripe_invoice_id,''),
            COALESCE(stripe_coupon_id,''),
            COALESCE(stripe_session_id,''),
            base_amount_pence,
            discount_amount_pence,
            payable_amount_pence,
            authorized_at,
            authorization_expires_at,
            status
        FROM commercial_referral_payment_authorizations
        WHERE stripe_coupon_id = $1
          AND status IN ('submitted','paid')
    `, couponID).Scan(
		&result.RequestID,
		&result.RewardID,
		&result.UserID,
		&result.PlanID,
		&result.Kind,
		&result.CustomerID,
		&result.PriceID,
		&result.ProductID,
		&result.SubscriptionID,
		&result.InvoiceID,
		&result.CouponID,
		&result.SessionID,
		&result.BaseAmountPence,
		&result.DiscountAmountPence,
		&result.PayableAmountPence,
		&result.AuthorizedAt,
		&result.ExpiresAt,
		&result.Status,
	)

	if err == sql.ErrNoRows {
		return nil, ErrWebhookInvalid
	}

	if err != nil {
		return nil, err
	}

	return &result, nil
}

func commercialReferralInvoiceHasDiscount(
	invoice *stripe.Invoice,
) bool {
	return invoice != nil &&
		(len(invoice.Discounts) != 0 ||
			len(invoice.TotalDiscountAmounts) != 0 ||
			invoice.Subtotal != invoice.Total)
}

func validateCommercialReferralCheckoutSession(
	session *stripe.CheckoutSession,
	authorization *referrals.CommercialPaymentAuthorization,
	details launchStripeInvoiceDetails,
) error {
	if session == nil ||
		authorization == nil ||
		authorization.Kind != "checkout" ||
		!validLaunchStripeIdentifier(session.ID, "cs_") ||
		session.ID != authorization.SessionID ||
		string(session.Mode) != "subscription" ||
		string(session.Status) != "complete" ||
		string(session.PaymentStatus) != "paid" ||
		string(session.Currency) != "gbp" ||
		session.Customer == nil ||
		session.Customer.ID != details.CustomerID ||
		session.Subscription == nil ||
		session.Subscription.ID != details.SubscriptionID ||
		session.Invoice == nil ||
		session.Invoice.ID != details.InvoiceID ||
		session.AmountSubtotal != details.BaseAmountPence ||
		session.AmountTotal != details.PayableAmountPence ||
		session.TotalDetails == nil ||
		session.TotalDetails.AmountDiscount != details.DiscountAmountPence ||
		session.TotalDetails.AmountTax != 0 ||
		session.TotalDetails.AmountShipping != 0 {
		return ErrWebhookInvalid
	}

	return nil
}

func buildCommercialReferralDiscountedPayment(
	request referrals.CommercialBillingPayment,
	authorization *referrals.CommercialPaymentAuthorization,
	details launchStripeInvoiceDetails,
	productID string,
	billingReason string,
	session *stripe.CheckoutSession,
	now time.Time,
) (referrals.CommercialBillingPayment, error) {
	var empty referrals.CommercialBillingPayment

	payment := request.Payment

	if authorization == nil ||
		request.PaidAuthorization != nil ||
		!request.PaymentHistoryVerified ||
		!validLaunchStripeIdentifier(request.FirstPaidInvoiceID, "in_") ||
		now.IsZero() ||
		authorization.RequestID == "" ||
		authorization.RewardID == 0 ||
		payment.UserID == 0 ||
		payment.PlanID == 0 ||
		authorization.UserID != payment.UserID ||
		authorization.PlanID != payment.PlanID ||
		authorization.CustomerID != payment.CustomerID ||
		authorization.PriceID != payment.PriceID ||
		authorization.ProductID != productID ||
		!validLaunchStripeIdentifier(productID, "prod_") ||
		!validLaunchStripeIdentifier(details.CouponID, "coupon_") ||
		!validLaunchStripeIdentifier(details.InvoiceID, "in_") ||
		!validLaunchStripeIdentifier(details.CustomerID, "cus_") ||
		!validLaunchStripeIdentifier(details.SubscriptionID, "sub_") ||
		!validLaunchStripeIdentifier(details.PriceID, "price_") ||
		authorization.CouponID != details.CouponID ||
		details.InvoiceID != payment.InvoiceID ||
		details.CustomerID != payment.CustomerID ||
		details.SubscriptionID != payment.SubscriptionID ||
		details.PriceID != payment.PriceID ||
		payment.Currency != "gbp" ||
		payment.BillingInterval != "monthly" ||
		details.BaseAmountPence < 3 ||
		details.BaseAmountPence > 2147483647 ||
		details.BaseAmountPence != authorization.BaseAmountPence ||
		details.DiscountAmountPence != authorization.DiscountAmountPence ||
		details.DiscountAmountPence != (details.BaseAmountPence*20+50)/100 ||
		details.PayableAmountPence != details.BaseAmountPence-details.DiscountAmountPence ||
		details.PayableAmountPence != authorization.PayableAmountPence ||
		details.PayableAmountPence != payment.AmountPaidPence ||
		details.PayableAmountPence <= 0 ||
		authorization.AuthorizedAt.IsZero() ||
		!authorization.ExpiresAt.After(authorization.AuthorizedAt) ||
		details.PaidAt.IsZero() ||
		!details.PaidAt.Equal(payment.PaidAt) ||
		details.PaidAt.After(now) ||
		details.PaidAt.Before(authorization.AuthorizedAt.Truncate(time.Second)) ||
		!details.PaidAt.Before(authorization.ExpiresAt) {
		return empty, ErrWebhookInvalid
	}

	switch payment.AccountFamily {
	case "solo", "duo", "small_team", "company":
	default:
		return empty, ErrWebhookInvalid
	}

	switch authorization.Status {
	case "submitted", "paid":
	default:
		return empty, ErrWebhookInvalid
	}

	if authorization.SubscriptionID != "" &&
		authorization.SubscriptionID != payment.SubscriptionID {
		return empty, ErrWebhookInvalid
	}

	if authorization.InvoiceID != "" &&
		authorization.InvoiceID != payment.InvoiceID {
		return empty, ErrWebhookInvalid
	}

	if authorization.Status == "paid" &&
		(authorization.SubscriptionID != payment.SubscriptionID ||
			authorization.InvoiceID != payment.InvoiceID) {
		return empty, ErrWebhookInvalid
	}

	switch authorization.Kind {
	case "checkout":
		if billingReason != "subscription_create" {
			return empty, ErrWebhookInvalid
		}

		if err := validateCommercialReferralCheckoutSession(
			session, authorization, details,
		); err != nil {
			return empty, err
		}

	case "renewal":
		if billingReason != "subscription_cycle" ||
			session != nil ||
			authorization.SessionID != "" ||
			authorization.SubscriptionID != payment.SubscriptionID ||
			authorization.InvoiceID != payment.InvoiceID {
			return empty, ErrWebhookInvalid
		}

	default:
		return empty, ErrWebhookInvalid
	}

	request.PaidAuthorization =
		&referrals.CommercialPaidAuthorizationEvidence{
			RequestID:           authorization.RequestID,
			RewardID:            authorization.RewardID,
			CouponID:            details.CouponID,
			SessionID:           authorization.SessionID,
			ProductID:           productID,
			BaseAmountPence:     details.BaseAmountPence,
			DiscountAmountPence: details.DiscountAmountPence,
			Payment:             payment,
			Verified:            true,
		}

	return request, nil
}

func (s *Service) handleCommercialReferralDiscountedInvoice(
	ctx context.Context,
	repository commercialReferralBillingRepository,
	invoice *stripe.Invoice,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	reader, ok := s.repo.(commercialReferralAuthorizationReader)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	if !commercialReferralInvoiceCandidate(invoice) ||
		!commercialReferralInvoiceHasDiscount(invoice) {
		return ErrWebhookInvalid
	}

	identity := commercialPaidInvoiceHistoryEvidence(invoice)

	if !validLaunchStripeIdentifier(identity.SubscriptionID, "sub_") {
		return ErrWebhookInvalid
	}

	params := &stripe.SubscriptionParams{}
	params.Context = ctx

	subscription, err := stripesubscription.Get(
		identity.SubscriptionID, params,
	)

	if err != nil {
		return fmt.Errorf("Stripe subscription retrieval: %w", err)
	}

	details, err := extractLaunchStripeInvoiceForReason(
		invoice, subscription, string(invoice.BillingReason),
	)

	if err != nil {
		return fmt.Errorf("Discounted invoice extraction: %w", err)
	}

	authorization, err :=
		reader.GetCommercialReferralInvoiceAuthorization(
			ctx, details.CouponID,
		)

	if err != nil {
		return fmt.Errorf("Persisted coupon authorization lookup: %w", err)
	}

	if authorization == nil {
		return ErrWebhookInvalid
	}

	productID, err := retrieveCommercialStripePrice(
		details.PriceID,
		details.BaseAmountPence,
		"monthly",
	)

	if err != nil {
		return fmt.Errorf("Stripe price and product verification: %w", err)
	}

	owner, err := repository.GetCommercialReferralPaymentOwner(
		ctx,
		details.CustomerID,
		details.SubscriptionID,
		details.PriceID,
	)

	if err != nil {
		return fmt.Errorf("Payment ownership verification: %w", err)
	}

	firstInvoiceID, err := retrieveCommercialFirstPaidInvoice(
		ctx, details.CustomerID, details.InvoiceID,
	)

	if err != nil {
		return fmt.Errorf("First paid invoice verification: %w", err)
	}

	request, err := buildCommercialReferralBillingPayment(
		invoice, owner, details.PriceID, firstInvoiceID,
	)

	if err != nil {
		return fmt.Errorf("Commercial payment construction: %w", err)
	}

	var session *stripe.CheckoutSession

	if authorization.Kind == "checkout" {
		if !validLaunchStripeIdentifier(
			authorization.SessionID, "cs_",
		) {
			return ErrWebhookInvalid
		}

		sessionParams := &stripe.CheckoutSessionParams{}
		sessionParams.Context = ctx

		session, err = stripesession.Get(
			authorization.SessionID, sessionParams,
		)

		if err != nil {
			return fmt.Errorf("Paid checkout session retrieval: %w", err)
		}
	}

	request, err = buildCommercialReferralDiscountedPayment(
		request,
		authorization,
		details,
		productID,
		string(invoice.BillingReason),
		session,
		time.Now().UTC(),
	)

	if err != nil {
		return fmt.Errorf("Discounted payment authorization: %w", err)
	}

	if err := repository.ProcessCommercialReferralBillingPayment(
		ctx, request,
	); err != nil {
		return fmt.Errorf("Commercial payment transaction: %w", err)
	}

	return nil
}
