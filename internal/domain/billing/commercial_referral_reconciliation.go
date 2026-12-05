package billing

import (
	"context"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripesession "github.com/stripe/stripe-go/v86/checkout/session"
	stripecoupon "github.com/stripe/stripe-go/v86/coupon"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

func verifyCommercialReferralRecoveryCoupon(
	a *referrals.CommercialPaymentAuthorization,
	coupon *stripe.Coupon,
	now time.Time,
) error {
	if a == nil ||
		coupon == nil ||
		now.IsZero() ||
		a.RequestID == "" ||
		a.CouponID == "" ||
		a.CouponID != commercialReferralCouponID(a.RequestID) ||
		coupon.ID != a.CouponID ||
		coupon.Valid ||
		coupon.RedeemBy <= 0 ||
		coupon.RedeemBy != a.ExpiresAt.Unix() ||
		now.Before(a.ExpiresAt) ||
		coupon.AmountOff != a.DiscountAmountPence ||
		string(coupon.Currency) != "gbp" ||
		string(coupon.Duration) != "once" ||
		coupon.MaxRedemptions != 1 ||
		coupon.AppliesTo == nil ||
		len(coupon.AppliesTo.Products) != 1 ||
		coupon.AppliesTo.Products[0] != a.ProductID {
		return ErrWebhookInvalid
	}

	return nil
}

func verifyCommercialReferralExpiredCheckout(
	a *referrals.CommercialPaymentAuthorization,
	session *stripe.CheckoutSession,
	now time.Time,
) error {
	if a == nil ||
		session == nil ||
		a.Kind != "checkout" ||
		a.Status != "submitted" ||
		!validLaunchStripeIdentifier(a.SessionID, "cs_") ||
		session.ID != a.SessionID ||
		session.Customer == nil ||
		session.Customer.ID != a.CustomerID ||
		session.Metadata["commercial_referral_request_id"] != a.RequestID ||
		string(session.Mode) != "subscription" ||
		string(session.Status) != "expired" ||
		string(session.PaymentStatus) != "unpaid" ||
		session.Subscription != nil ||
		session.PaymentIntent != nil ||
		session.Invoice != nil ||
		session.ExpiresAt <= 0 ||
		session.ExpiresAt > now.Unix() ||
		session.ExpiresAt > a.ExpiresAt.Unix() ||
		string(session.Currency) != "gbp" ||
		session.AmountSubtotal != a.BaseAmountPence ||
		session.AmountTotal != a.PayableAmountPence ||
		session.TotalDetails == nil ||
		session.TotalDetails.AmountDiscount != a.DiscountAmountPence ||
		session.TotalDetails.AmountTax != 0 ||
		session.TotalDetails.AmountShipping != 0 {
		return ErrWebhookInvalid
	}

	return nil
}

func verifyCommercialReferralVoidRenewal(
	a *referrals.CommercialPaymentAuthorization,
	invoice *stripe.Invoice,
) error {
	if a == nil ||
		invoice == nil ||
		a.Kind != "renewal" ||
		a.Status != "submitted" ||
		!validLaunchStripeIdentifier(a.InvoiceID, "in_") ||
		!validLaunchStripeIdentifier(a.SubscriptionID, "sub_") ||
		invoice.ID != a.InvoiceID ||
		invoice.Customer == nil ||
		invoice.Customer.ID != a.CustomerID ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID != a.SubscriptionID ||
		invoice.Metadata["commercial_referral_request_id"] != a.RequestID ||
		string(invoice.Status) != "void" ||
		string(invoice.BillingReason) != "subscription_cycle" ||
		string(invoice.Currency) != "gbp" ||
		invoice.AmountPaid != 0 ||
		invoice.AmountRemaining != 0 ||
		invoice.AutoAdvance ||
		invoice.Subtotal != a.BaseAmountPence ||
		invoice.Total != a.PayableAmountPence ||
		len(invoice.Discounts) != 1 ||
		invoice.Discounts[0] == nil ||
		invoice.Discounts[0].Source == nil ||
		invoice.Discounts[0].Source.Coupon == nil ||
		invoice.Discounts[0].Source.Coupon.ID != a.CouponID {
		return ErrWebhookInvalid
	}

	return nil
}

func buildCommercialReferralRecoveryEvidence(
	a *referrals.CommercialPaymentAuthorization,
	coupon *stripe.Coupon,
	session *stripe.CheckoutSession,
	invoice *stripe.Invoice,
	now time.Time,
) (referrals.CommercialAuthorizationRecoveryEvidence, error) {
	var evidence referrals.CommercialAuthorizationRecoveryEvidence

	if a == nil ||
		now.IsZero() ||
		a.UserID == 0 ||
		a.RewardID == 0 ||
		a.PlanID == 0 ||
		a.Status != "submitted" ||
		!validLaunchStripeIdentifier(a.CustomerID, "cus_") ||
		!validLaunchStripeIdentifier(a.ProductID, "prod_") ||
		a.BaseAmountPence < 3 ||
		a.BaseAmountPence > 2147483647 ||
		a.DiscountAmountPence != (a.BaseAmountPence*20+50)/100 ||
		a.PayableAmountPence != a.BaseAmountPence-a.DiscountAmountPence ||
		a.AuthorizedAt.IsZero() ||
		!a.ExpiresAt.After(a.AuthorizedAt) ||
		a.ExpiresAt.After(a.AuthorizedAt.Add(24*time.Hour)) ||
		now.Before(a.ExpiresAt) {
		return evidence, ErrWebhookInvalid
	}

	if err := verifyCommercialReferralRecoveryCoupon(
		a, coupon, now,
	); err != nil {
		return evidence, err
	}

	switch a.Kind {
	case "checkout":
		if invoice != nil ||
			a.SubscriptionID != "" ||
			a.InvoiceID != "" {
			return evidence, ErrWebhookInvalid
		}

		if err := verifyCommercialReferralExpiredCheckout(
			a, session, now,
		); err != nil {
			return evidence, err
		}

	case "renewal":
		if session != nil || a.SessionID != "" {
			return evidence, ErrWebhookInvalid
		}

		if err := verifyCommercialReferralVoidRenewal(
			a, invoice,
		); err != nil {
			return evidence, err
		}

	default:
		return evidence, ErrWebhookInvalid
	}

	evidence = referrals.CommercialAuthorizationRecoveryEvidence{
		UserID:            a.UserID,
		RewardID:          a.RewardID,
		RequestID:         a.RequestID,
		CustomerID:        a.CustomerID,
		CouponID:          a.CouponID,
		SessionID:         a.SessionID,
		SubscriptionID:    a.SubscriptionID,
		InvoiceID:         a.InvoiceID,
		VerifiedAt:        now,
		StripeVerified:    true,
		PaymentImpossible: true,
		CouponUnusable:    true,
	}

	return evidence, nil
}

// Internal reconciliation only. Never expose evidence flags
// or Stripe object selection to customer-controlled input.
func (s *Service) reconcileCommercialReferralRecovery(
	ctx context.Context,
	userID uint,
	requestID string,
) error {
	if commercialReferralBillingReleased &&
		(s == nil || s.cfg.SecretKey == "") {
		return errCommercialReferralBillingNotReady
	}

	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	if s == nil || userID == 0 || requestID == "" {
		return ErrInvalidInput
	}

	reader, ok := s.repo.(commercialReferralRecoveryReader)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	repository, ok := s.repo.(commercialReferralRecoveryRepository)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	a, err := reader.GetCommercialReferralRecoveryAuthorization(
		ctx, userID, requestID,
	)

	if err != nil {
		return err
	}

	if a == nil ||
		a.UserID != userID ||
		a.RequestID != requestID ||
		a.Status != "submitted" ||
		a.CouponID != commercialReferralCouponID(requestID) {
		return ErrWebhookInvalid
	}

	if time.Now().UTC().Before(a.ExpiresAt) {
		return errCommercialRecoveryDeferred
	}

	var session *stripe.CheckoutSession
	var invoice *stripe.Invoice

	switch a.Kind {
	case "checkout":
		if !validLaunchStripeIdentifier(a.SessionID, "cs_") {
			return ErrWebhookInvalid
		}

		params := &stripe.CheckoutSessionParams{}
		params.Context = ctx

		session, err = (&stripesession.Client{B: stripe.GetBackend(stripe.APIBackend), Key: s.cfg.SecretKey}).Get(a.SessionID, params)

	case "renewal":
		if !validLaunchStripeIdentifier(a.InvoiceID, "in_") {
			return ErrWebhookInvalid
		}

		params := &stripe.InvoiceParams{}
		params.Context = ctx
		params.AddExpand("discounts")

		invoice, err = (&stripeinvoice.Client{B: stripe.GetBackend(stripe.APIBackend), Key: s.cfg.SecretKey}).Get(a.InvoiceID, params)

	default:
		return ErrWebhookInvalid
	}

	if err != nil {
		return err
	}

	couponParams := &stripe.CouponParams{}
	couponParams.Context = ctx
	couponParams.AddExpand("applies_to")

	coupon, err := (&stripecoupon.Client{B: stripe.GetBackend(stripe.APIBackend), Key: s.cfg.SecretKey}).Get(
		a.CouponID, couponParams,
	)

	if err != nil {
		return err
	}

	evidence, err := buildCommercialReferralRecoveryEvidence(
		a, coupon, session, invoice, time.Now().UTC(),
	)

	if err != nil {
		return err
	}

	return repository.RecoverCommercialPaymentAuthorization(
		ctx, evidence,
	)
}
