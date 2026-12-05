package billing

import (
	"context"
	"crypto/sha256"
	"fmt"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
	"github.com/stripe/stripe-go/v86"
	stripesession "github.com/stripe/stripe-go/v86/checkout/session"
	stripecoupon "github.com/stripe/stripe-go/v86/coupon"
	stripeinvoice "github.com/stripe/stripe-go/v86/invoice"
)

type commercialReferralExecutionRepository interface {
	ReserveCommercialPaymentAuthorization(
		context.Context,
		referrals.CommercialAuthorizationRequest,
	) (*referrals.CommercialPaymentAuthorization, error)

	BindCommercialAuthorizationCoupon(
		context.Context, uint, string, string,
	) error

	SubmitCommercialPaymentAuthorization(
		context.Context,
		referrals.CommercialAuthorizationSubmission,
	) error
}

func (r *SQLRepository) ReserveCommercialPaymentAuthorization(
	ctx context.Context,
	request referrals.CommercialAuthorizationRequest,
) (*referrals.CommercialPaymentAuthorization, error) {
	if !commercialReferralBillingReleased {
		return nil, errCommercialReferralBillingNotReady
	}

	return referrals.NewSQLRepository(r.db).
		ReserveCommercialPaymentAuthorization(ctx, request)
}

func (r *SQLRepository) BindCommercialAuthorizationCoupon(
	ctx context.Context,
	userID uint,
	requestID string,
	couponID string,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	return referrals.NewSQLRepository(r.db).
		BindCommercialAuthorizationCoupon(
			ctx, userID, requestID, couponID,
		)
}

func (r *SQLRepository) SubmitCommercialPaymentAuthorization(
	ctx context.Context,
	submission referrals.CommercialAuthorizationSubmission,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	return referrals.NewSQLRepository(r.db).
		SubmitCommercialPaymentAuthorization(ctx, submission)
}

var _ commercialReferralExecutionRepository = (*SQLRepository)(nil)

func commercialReferralCouponID(requestID string) string {
	digest := sha256.Sum256([]byte(requestID))
	return fmt.Sprintf("coupon_jobira_ref_%x", digest[:24])
}

func validateCommercialReferralExecution(
	authorization *referrals.CommercialPaymentAuthorization,
	now time.Time,
) error {
	if authorization == nil ||
		now.IsZero() ||
		authorization.UserID == 0 ||
		authorization.PlanID == 0 ||
		authorization.RewardID == 0 ||
		authorization.RequestID == "" ||
		!validLaunchStripeIdentifier(
			authorization.CustomerID, "cus_",
		) ||
		!validLaunchStripeIdentifier(
			authorization.PriceID, "price_",
		) ||
		!validLaunchStripeIdentifier(
			authorization.ProductID, "prod_",
		) ||
		authorization.BaseAmountPence < 3 ||
		authorization.BaseAmountPence > 2147483647 ||
		authorization.DiscountAmountPence !=
			(authorization.BaseAmountPence*20+50)/100 ||
		authorization.PayableAmountPence !=
			authorization.BaseAmountPence-
				authorization.DiscountAmountPence ||
		authorization.PayableAmountPence <= 0 ||
		authorization.AuthorizedAt.IsZero() ||
		authorization.AuthorizedAt.After(now) ||
		!authorization.ExpiresAt.After(now) ||
		authorization.ExpiresAt.After(
			authorization.AuthorizedAt.Add(24*time.Hour),
		) {
		return ErrInvalidInput
	}

	switch authorization.Status {
	case "reserved":
		if authorization.CouponID != "" ||
			authorization.SessionID != "" {
			return ErrInvalidInput
		}

	case "coupon_created", "submitted":
		if authorization.CouponID !=
			commercialReferralCouponID(
				authorization.RequestID,
			) {
			return ErrInvalidInput
		}

	default:
		return ErrInvalidInput
	}

	switch authorization.Kind {
	case "checkout":
		if authorization.SubscriptionID != "" ||
			authorization.InvoiceID != "" {
			return ErrInvalidInput
		}

		if authorization.Status == "submitted" {
			if !validLaunchStripeIdentifier(
				authorization.SessionID, "cs_",
			) {
				return ErrInvalidInput
			}
		} else if authorization.SessionID != "" {
			return ErrInvalidInput
		}

	case "renewal":
		if authorization.SessionID != "" ||
			!validLaunchStripeIdentifier(
				authorization.SubscriptionID, "sub_",
			) ||
			!validLaunchStripeIdentifier(
				authorization.InvoiceID, "in_",
			) {
			return ErrInvalidInput
		}

	default:
		return ErrInvalidInput
	}

	return nil
}

func commercialReferralLaunchMoney(
	authorization *referrals.CommercialPaymentAuthorization,
) launchInvoiceAuthorization {
	expires := authorization.ExpiresAt

	return launchInvoiceAuthorization{
		BaseAmountPence:     authorization.BaseAmountPence,
		DiscountAmountPence: authorization.DiscountAmountPence,
		PayableAmountPence:  authorization.PayableAmountPence,
		DiscountEndsAt:      &expires,
	}
}

func buildCommercialReferralCoupon(
	authorization *referrals.CommercialPaymentAuthorization,
	now time.Time,
) (*stripe.CouponParams, error) {
	if err := validateCommercialReferralExecution(
		authorization, now,
	); err != nil {
		return nil, err
	}

	params, err := buildLaunchStripeCoupon(
		commercialReferralLaunchMoney(authorization),
		authorization.ProductID,
		authorization.RequestID,
		now,
	)

	if err != nil {
		return nil, err
	}

	params.ID = stripe.String(
		commercialReferralCouponID(
			authorization.RequestID,
		),
	)

	params.SetIdempotencyKey(
		"jobira-referral-coupon-" + authorization.RequestID,
	)

	return params, nil
}

func verifyCommercialReferralCoupon(
	coupon *stripe.Coupon,
	authorization *referrals.CommercialPaymentAuthorization,
) error {
	if coupon == nil ||
		authorization == nil ||
		coupon.ID != commercialReferralCouponID(
			authorization.RequestID,
		) ||
		!coupon.Valid ||
		coupon.AmountOff != authorization.DiscountAmountPence ||
		string(coupon.Currency) != "gbp" ||
		string(coupon.Duration) != "once" ||
		coupon.MaxRedemptions != 1 ||
		coupon.RedeemBy != authorization.ExpiresAt.Unix() ||
		coupon.AppliesTo == nil ||
		len(coupon.AppliesTo.Products) != 1 ||
		coupon.AppliesTo.Products[0] != authorization.ProductID {
		return ErrWebhookInvalid
	}

	return nil
}

func ensureCommercialReferralCoupon(
	ctx context.Context,
	repository commercialReferralExecutionRepository,
	authorization *referrals.CommercialPaymentAuthorization,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	params, err := buildCommercialReferralCoupon(
		authorization, time.Now().UTC(),
	)

	if err != nil {
		return err
	}

	var coupon *stripe.Coupon

	if authorization.Status == "reserved" {
		params.Context = ctx
		params.AddExpand("applies_to")

		coupon, err = stripecoupon.New(params)
	} else {
		get := &stripe.CouponParams{}
		get.Context = ctx
		get.AddExpand("applies_to")

		coupon, err = stripecoupon.Get(
			authorization.CouponID, get,
		)
	}

	if err != nil {
		return err
	}

	if err := verifyCommercialReferralCoupon(
		coupon, authorization,
	); err != nil {
		return err
	}

	if err := repository.BindCommercialAuthorizationCoupon(
		ctx,
		authorization.UserID,
		authorization.RequestID,
		coupon.ID,
	); err != nil {
		return err
	}

	authorization.CouponID = coupon.ID

	if authorization.Status == "reserved" {
		authorization.Status = "coupon_created"
	}

	return nil
}

func buildCommercialReferralCheckoutParams(
	authorization *referrals.CommercialPaymentAuthorization,
	successURL string,
	cancelURL string,
	now time.Time,
) (*stripe.CheckoutSessionParams, error) {
	if err := validateCommercialReferralExecution(
		authorization, now,
	); err != nil {
		return nil, err
	}

	if authorization.Kind != "checkout" ||
		authorization.Status != "coupon_created" ||
		successURL == "" ||
		cancelURL == "" {
		return nil, ErrInvalidInput
	}

	expiresAt, err := launchCheckoutExpiration(
		now, authorization.ExpiresAt,
	)

	if err != nil {
		return nil, err
	}

	params := &stripe.CheckoutSessionParams{
		Mode:              stripe.String("subscription"),
		Customer:          stripe.String(authorization.CustomerID),
		ClientReferenceID: stripe.String(fmt.Sprint(authorization.UserID)),
		SuccessURL:        stripe.String(successURL),
		CancelURL:         stripe.String(cancelURL),
		ExpiresAt:         stripe.Int64(expiresAt),
		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				Price:    stripe.String(authorization.PriceID),
				Quantity: stripe.Int64(1),
			},
		},
		Discounts: []*stripe.CheckoutSessionDiscountParams{
			{
				Coupon: stripe.String(authorization.CouponID),
			},
		},
		Metadata: map[string]string{
			"commercial_referral_request_id": authorization.RequestID,
			"user_id":                        fmt.Sprint(authorization.UserID),
			"plan_id":                        fmt.Sprint(authorization.PlanID),
		},
	}

	params.SetIdempotencyKey(
		"jobira-referral-checkout-" + authorization.RequestID,
	)

	return params, nil
}

func verifyCommercialReferralOpenCheckout(
	session *stripe.CheckoutSession,
	authorization *referrals.CommercialPaymentAuthorization,
	expiresAt int64,
) error {
	if session == nil ||
		authorization == nil ||
		session.Metadata["commercial_referral_request_id"] !=
			authorization.RequestID ||
		session.TotalDetails == nil ||
		session.TotalDetails.AmountShipping != 0 {
		return ErrWebhookInvalid
	}

	// Reuse the established checkout verifier without
	// modifying the original Stripe response.
	copySession := *session

	copySession.Metadata = map[string]string{
		"launch_request_id": authorization.RequestID,
	}

	return verifyLaunchCheckoutSession(
		&copySession,
		authorization.CustomerID,
		authorization.RequestID,
		commercialReferralLaunchMoney(authorization),
		expiresAt,
	)
}

// The caller must supply server-configured redirect URLs.
// This internal executor is not yet exposed to checkout routes.
func (s *Service) executeCommercialReferralCheckout(
	ctx context.Context,
	authorization *referrals.CommercialPaymentAuthorization,
	successURL string,
	cancelURL string,
) (*stripe.CheckoutSession, error) {
	if !commercialReferralBillingReleased {
		return nil, errCommercialReferralBillingNotReady
	}

	repository, ok := s.repo.(commercialReferralExecutionRepository)

	if !ok {
		return nil, errCommercialReferralBillingNotReady
	}

	if err := validateCommercialReferralExecution(
		authorization, time.Now().UTC(),
	); err != nil {
		return nil, err
	}

	if authorization.Kind == "checkout" &&
		authorization.Status == "submitted" {
		return s.resumeSubmittedCommercialCheckout(
			ctx, authorization,
		)
	}

	if authorization.Kind != "checkout" {
		return nil, errCommercialReferralBillingNotReady
	}

	if err := authorizeCheckoutAccount(
		ctx, s.repo,
		authorization.UserID,
		authorization.PlanID,
	); err != nil {
		return nil, err
	}

	productID, err := retrieveCommercialStripePrice(
		authorization.PriceID,
		authorization.BaseAmountPence,
		"monthly",
	)

	if err != nil {
		return nil, err
	}

	if productID != authorization.ProductID {
		return nil, ErrInvalidInput
	}

	if err := ensureCommercialReferralCoupon(
		ctx, repository, authorization,
	); err != nil {
		return nil, err
	}

	params, err := buildCommercialReferralCheckoutParams(
		authorization, successURL, cancelURL, time.Now().UTC(),
	)

	if err != nil {
		return nil, err
	}

	params.Context = ctx

	session, err := stripesession.New(params)

	if err != nil {
		return nil, err
	}

	if err := verifyCommercialReferralOpenCheckout(
		session, authorization, *params.ExpiresAt,
	); err != nil {
		return nil, err
	}

	if err := repository.SubmitCommercialPaymentAuthorization(
		ctx,
		referrals.CommercialAuthorizationSubmission{
			UserID:    authorization.UserID,
			RequestID: authorization.RequestID,
			CouponID:  authorization.CouponID,
			SessionID: session.ID,
		},
	); err != nil {
		return nil, err
	}

	// The checkout route must persist its ordinary billing
	// session record before returning this URL to a customer.
	return session, nil
}

func validateCommercialReferralDraft(
	invoice *stripe.Invoice,
	authorization *referrals.CommercialPaymentAuthorization,
) error {
	if invoice == nil ||
		authorization == nil ||
		authorization.Kind != "renewal" ||
		invoice.ID != authorization.InvoiceID ||
		invoice.Customer == nil ||
		invoice.Customer.ID != authorization.CustomerID ||
		invoice.Parent == nil ||
		invoice.Parent.SubscriptionDetails == nil ||
		invoice.Parent.SubscriptionDetails.Subscription == nil ||
		invoice.Parent.SubscriptionDetails.Subscription.ID !=
			authorization.SubscriptionID ||
		string(invoice.Status) != "draft" ||
		string(invoice.BillingReason) != "subscription_cycle" ||
		string(invoice.Currency) != "gbp" ||
		invoice.Subtotal != authorization.BaseAmountPence ||
		invoice.Total != authorization.BaseAmountPence ||
		invoice.AmountDue != authorization.BaseAmountPence ||
		invoice.AmountPaid != 0 ||
		invoice.StartingBalance != 0 ||
		invoice.EndingBalance != 0 ||
		invoice.AmountShipping != 0 ||
		len(invoice.TotalPretaxCreditAmounts) != 0 ||
		len(invoice.Discounts) != 0 ||
		len(invoice.TotalDiscountAmounts) != 0 {
		return ErrWebhookInvalid
	}

	for _, tax := range invoice.TotalTaxes {
		if tax == nil || tax.Amount != 0 {
			return ErrWebhookInvalid
		}
	}

	return nil
}

func buildCommercialReferralRenewalUpdate(
	invoice *stripe.Invoice,
	authorization *referrals.CommercialPaymentAuthorization,
	now time.Time,
) (*stripe.InvoiceParams, error) {
	if err := validateCommercialReferralExecution(
		authorization, now,
	); err != nil {
		return nil, err
	}

	if err := validateCommercialReferralDraft(
		invoice, authorization,
	); err != nil {
		return nil, err
	}

	if invoice.AutoAdvance ||
		authorization.Status != "coupon_created" {
		return nil, ErrWebhookInvalid
	}

	params := &stripe.InvoiceParams{
		AutoAdvance: stripe.Bool(false),
		Discounts: []*stripe.InvoiceDiscountParams{
			{
				Coupon: stripe.String(authorization.CouponID),
			},
		},
		Metadata: map[string]string{
			"commercial_referral_request_id": authorization.RequestID,
		},
	}

	params.AddExpand("discounts")
	params.SetIdempotencyKey(
		"jobira-referral-renewal-" + authorization.RequestID,
	)

	return params, nil
}

func verifyCommercialReferralHeldRenewal(
	invoice *stripe.Invoice,
	authorization *referrals.CommercialPaymentAuthorization,
) error {
	if invoice == nil ||
		authorization == nil ||
		invoice.Metadata["commercial_referral_request_id"] !=
			authorization.RequestID {
		return ErrWebhookInvalid
	}

	copyInvoice := *invoice

	copyInvoice.Metadata = map[string]string{
		"launch_request_id": authorization.RequestID,
	}

	var launchAuthorization launchRenewalAuthorization

	launchAuthorization.CustomerID = authorization.CustomerID
	launchAuthorization.SubscriptionID = authorization.SubscriptionID
	launchAuthorization.PriceID = authorization.PriceID
	launchAuthorization.Decision.Authorization =
		commercialReferralLaunchMoney(authorization)

	return verifyLaunchRenewalUpdatedInvoice(
		&copyInvoice,
		authorization.InvoiceID,
		authorization.CouponID,
		authorization.RequestID,
		launchAuthorization,
	)
}

// The caller must retrieve the invoice and subscription
// independently from Stripe before invoking this executor.
func (s *Service) executeCommercialReferralRenewal(
	ctx context.Context,
	invoice *stripe.Invoice,
	subscription *stripe.Subscription,
	authorization *referrals.CommercialPaymentAuthorization,
) error {
	if !commercialReferralBillingReleased {
		return errCommercialReferralBillingNotReady
	}

	repository, ok := s.repo.(commercialReferralExecutionRepository)

	if !ok {
		return errCommercialReferralBillingNotReady
	}

	if err := validateCommercialReferralExecution(
		authorization, time.Now().UTC(),
	); err != nil {
		return err
	}

	if authorization.Status == "submitted" {
		return s.finalizeCommercialReferralRenewal(ctx, authorization)
	}
	// Resume an already-discounted renewal without applying
	// another coupon or creating another authorization.
	if authorization.Status == "coupon_created" &&
		invoice != nil &&
		len(invoice.Discounts) != 0 {

		if err := verifyCommercialReferralHeldRenewal(
			invoice, authorization,
		); err != nil {
			return fmt.Errorf(
				"Existing renewal discount verification: %w", err,
			)
		}

		var lineAuthorization launchRenewalAuthorization
		lineAuthorization.CustomerID = authorization.CustomerID
		lineAuthorization.SubscriptionID = authorization.SubscriptionID
		lineAuthorization.PriceID = authorization.PriceID

		if err := verifyLaunchRenewalLine(
			invoice, subscription, lineAuthorization,
		); err != nil {
			return fmt.Errorf(
				"Existing renewal line verification: %w", err,
			)
		}

		if subscription == nil ||
			subscription.Items == nil ||
			subscription.Items.HasMore ||
			len(subscription.Items.Data) != 1 ||
			subscription.Items.Data[0] == nil ||
			invoice.Lines == nil ||
			invoice.Lines.HasMore ||
			len(invoice.Lines.Data) != 1 ||
			invoice.Lines.Data[0] == nil ||
			invoice.Lines.Data[0].Period == nil {
			return ErrWebhookInvalid
		}

		item := subscription.Items.Data[0]
		line := invoice.Lines.Data[0]

		if err := verifyLaunchRenewalBillingPeriod(
			item.CurrentPeriodStart,
			item.CurrentPeriodEnd,
			line.Period.Start,
			line.Period.End,
		); err != nil {
			return fmt.Errorf(
				"Existing renewal period verification: %w", err,
			)
		}

		productID, err := retrieveCommercialStripePrice(
			authorization.PriceID,
			authorization.BaseAmountPence,
			"monthly",
		)
		if err != nil {
			return err
		}

		if productID != authorization.ProductID {
			return ErrInvalidInput
		}

		if err := repository.SubmitCommercialPaymentAuthorization(
			ctx,
			referrals.CommercialAuthorizationSubmission{
				UserID:         authorization.UserID,
				RequestID:      authorization.RequestID,
				CouponID:       authorization.CouponID,
				SubscriptionID: authorization.SubscriptionID,
				InvoiceID:      authorization.InvoiceID,
			},
		); err != nil {
			return fmt.Errorf(
				"Existing renewal authorization submission: %w", err,
			)
		}

		submitted := *authorization
		submitted.Status = "submitted"

		return s.finalizeCommercialReferralRenewal(
			ctx, &submitted,
		)
	}

	if err := validateCommercialReferralDraft(
		invoice, authorization,
	); err != nil {
		return err
	}

	var lineAuthorization launchRenewalAuthorization

	lineAuthorization.CustomerID = authorization.CustomerID
	lineAuthorization.SubscriptionID = authorization.SubscriptionID
	lineAuthorization.PriceID = authorization.PriceID

	if err := verifyLaunchRenewalLine(
		invoice, subscription, lineAuthorization,
	); err != nil {
		return err
	}

	productID, err := retrieveCommercialStripePrice(
		authorization.PriceID,
		authorization.BaseAmountPence,
		"monthly",
	)

	if err != nil {
		return err
	}

	if productID != authorization.ProductID {
		return ErrInvalidInput
	}

	hold := &stripe.InvoiceParams{
		AutoAdvance: stripe.Bool(false),
	}

	hold.Context = ctx
	hold.SetIdempotencyKey(
		"jobira-referral-hold-" + authorization.RequestID,
	)

	held, err := stripeinvoice.Update(
		authorization.InvoiceID, hold,
	)

	if err != nil {
		return err
	}

	if held == nil || held.AutoAdvance {
		return ErrWebhookInvalid
	}

	if err := validateCommercialReferralDraft(
		held, authorization,
	); err != nil {
		return err
	}

	if err := verifyLaunchRenewalLine(
		held, subscription, lineAuthorization,
	); err != nil {
		return err
	}

	if err := ensureCommercialReferralCoupon(
		ctx, repository, authorization,
	); err != nil {
		return err
	}

	params, err := buildCommercialReferralRenewalUpdate(
		held, authorization, time.Now().UTC(),
	)

	if err != nil {
		return err
	}

	params.Context = ctx

	updated, err := stripeinvoice.Update(
		authorization.InvoiceID, params,
	)

	if err != nil {
		return err
	}

	if err := verifyCommercialReferralHeldRenewal(
		updated, authorization,
	); err != nil {
		return err
	}

	if err := verifyLaunchRenewalLine(
		updated, subscription, lineAuthorization,
	); err != nil {
		return err
	}

	if err := repository.SubmitCommercialPaymentAuthorization(
		ctx,
		referrals.CommercialAuthorizationSubmission{
			UserID:         authorization.UserID,
			RequestID:      authorization.RequestID,
			CouponID:       authorization.CouponID,
			SubscriptionID: authorization.SubscriptionID,
			InvoiceID:      authorization.InvoiceID,
		},
	); err != nil {
		return err
	}

	return s.finalizeCommercialReferralRenewal(ctx, authorization)
}
