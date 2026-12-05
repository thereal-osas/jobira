package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"
	checkoutsession "github.com/stripe/stripe-go/v86/checkout/session"
	stripecoupon "github.com/stripe/stripe-go/v86/coupon"
)

// Remains closed until promotional payment verification
// and recovery are connected to the webhook lifecycle.
const launchDiscountCheckoutReleased = false

func validateLaunchCheckoutExecutionGate(
	discountAmount int64,
) error {
	if discountAmount < 0 {
		return ErrInvalidInput
	}

	if discountAmount > 0 && !launchDiscountCheckoutReleased {
		return ErrLaunchDiscountNotReady
	}

	return nil
}

func newLaunchCheckoutRequestID() (string, error) {
	var randomBytes [24]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return "", err
	}

	return "launch-" + hex.EncodeToString(randomBytes[:]), nil
}

func launchCheckoutExpiration(
	now time.Time,
	deadline time.Time,
) (int64, error) {
	if now.IsZero() ||
		deadline.IsZero() ||
		!deadline.After(now.Add(35*time.Minute)) {
		return 0, ErrLaunchDiscountNotReady
	}

	expires := now.Add(24*time.Hour - time.Minute)
	latest := deadline.Add(-time.Minute)

	if latest.Before(expires) {
		expires = latest
	}

	if !expires.After(now.Add(30 * time.Minute)) {
		return 0, ErrLaunchDiscountNotReady
	}

	return expires.Unix(), nil
}

func verifyLaunchCheckoutSession(
	session *stripe.CheckoutSession,
	customerID string,
	requestID string,
	authorization launchInvoiceAuthorization,
	expiresAt int64,
) error {
	if session == nil ||
		!strings.HasPrefix(session.ID, "cs_") ||
		len(session.ID) <= 3 ||
		!strings.HasPrefix(
			session.URL,
			"https://checkout.stripe.com/",
		) ||
		string(session.Mode) != "subscription" ||
		string(session.Status) != "open" ||
		session.Customer == nil ||
		customerID == "" ||
		session.Customer.ID != customerID ||
		requestID == "" ||
		session.Metadata["launch_request_id"] != requestID ||
		string(session.Currency) != "gbp" ||
		authorization.BaseAmountPence <= 0 ||
		authorization.DiscountAmountPence <= 0 ||
		authorization.PayableAmountPence <= 0 ||
		authorization.PayableAmountPence !=
			authorization.BaseAmountPence-
				authorization.DiscountAmountPence ||
		session.AmountSubtotal !=
			authorization.BaseAmountPence ||
		session.AmountTotal !=
			authorization.PayableAmountPence ||
		session.TotalDetails == nil ||
		session.TotalDetails.AmountDiscount !=
			authorization.DiscountAmountPence ||
		session.TotalDetails.AmountTax != 0 ||
		authorization.DiscountEndsAt == nil ||
		expiresAt <= 0 ||
		session.ExpiresAt != expiresAt ||
		!time.Unix(session.ExpiresAt, 0).Before(
			*authorization.DiscountEndsAt,
		) {
		return ErrCheckoutSessionError
	}

	return nil
}

func (s *Service) executeLaunchDiscountCheckout(
	ctx context.Context,
	userID uint,
	plan *BillingPlan,
	customerID string,
	params *stripe.CheckoutSessionParams,
) (*CheckoutSessionResponse, error) {
	if userID == 0 ||
		plan == nil ||
		plan.ID == 0 ||
		customerID == "" ||
		params == nil {
		return nil, ErrInvalidInput
	}

	reader, ok := s.repo.(launchCheckoutPricingReader)
	if !ok {
		return nil, ErrLaunchDiscountNotReady
	}

	repository, ok := s.repo.(launchPaymentRepository)
	if !ok {
		return nil, ErrLaunchDiscountNotReady
	}

	pricing, err := reader.GetLaunchCheckoutPricing(
		ctx,
		userID,
		plan.ID,
	)
	if err != nil {
		return nil, err
	}

	if pricing.DiscountAmountPence <= 0 {
		return nil, ErrLaunchDiscountNotReady
	}

	if err := validateLaunchCheckoutExecutionGate(
		pricing.DiscountAmountPence,
	); err != nil {
		return nil, err
	}

	if err := authorizeCheckoutAccount(
		ctx,
		s.repo,
		userID,
		plan.ID,
	); err != nil {
		return nil, err
	}

	now := time.Now().UTC()

	authorization, err := authorizeLaunchInvoice(
		pricing,
		pricing.BillingInterval,
		"gbp",
		now,
	)
	if err != nil {
		return nil, err
	}

	if authorization.DiscountEndsAt == nil {
		return nil, ErrLaunchDiscountNotReady
	}

	if _, err := launchCheckoutExpiration(
		now,
		*authorization.DiscountEndsAt,
	); err != nil {
		return nil, err
	}

	productID, err := retrieveCommercialStripePrice(
		plan.StripePriceID,
		authorization.BaseAmountPence,
		pricing.BillingInterval,
	)
	if err != nil {
		return nil, err
	}

	requestID, err := newLaunchCheckoutRequestID()
	if err != nil {
		return nil, err
	}

	reservation, err := repository.ReserveLaunchCheckout(
		ctx,
		requestID,
		userID,
		plan.ID,
		customerID,
		plan.StripePriceID,
		productID,
		authorization,
	)
	if err != nil {
		return nil, err
	}

	if reservation == nil ||
		reservation.RequestID != requestID ||
		reservation.UserID != userID ||
		reservation.PlanID != plan.ID ||
		reservation.CustomerID != customerID ||
		reservation.PriceID != plan.StripePriceID ||
		reservation.ProductID != productID ||
		reservation.BaseAmountPence !=
			authorization.BaseAmountPence ||
		reservation.DiscountAmountPence !=
			authorization.DiscountAmountPence ||
		reservation.PayableAmountPence !=
			authorization.PayableAmountPence ||
		!reservation.DiscountEndsAt.Equal(
			*authorization.DiscountEndsAt,
		) {
		return nil, ErrLaunchDiscountNotReady
	}

	couponParams, err := buildLaunchStripeCoupon(
		authorization,
		productID,
		requestID,
		time.Now().UTC(),
	)
	if err != nil {
		return nil, err
	}

	couponParams.Context = ctx

	coupon, err := stripecoupon.New(couponParams)
	if err != nil {
		return nil, err
	}

	if coupon == nil ||
		strings.TrimSpace(coupon.ID) == "" ||
		!coupon.Valid ||
		coupon.AmountOff != authorization.DiscountAmountPence ||
		string(coupon.Currency) != "gbp" ||
		string(coupon.Duration) != "once" ||
		coupon.MaxRedemptions != 1 ||
		coupon.RedeemBy != authorization.DiscountEndsAt.Unix() {
		return nil, ErrCheckoutSessionError
	}

	if err := repository.BindLaunchCheckoutCoupon(
		ctx,
		requestID,
		coupon.ID,
	); err != nil {
		return nil, err
	}

	expiresAt, err := launchCheckoutExpiration(
		time.Now().UTC(),
		reservation.DiscountEndsAt,
	)
	if err != nil {
		return nil, err
	}

	params.Context = ctx
	params.ExpiresAt = stripe.Int64(expiresAt)
	params.AllowPromotionCodes = nil

	params.Discounts = []*stripe.CheckoutSessionDiscountParams{
		{
			Coupon: stripe.String(coupon.ID),
		},
	}

	if params.Metadata == nil {
		params.Metadata = make(map[string]string)
	}

	params.Metadata["launch_request_id"] = requestID

	params.SetIdempotencyKey(
		"jobira-launch-checkout-" + requestID,
	)

	session, err := checkoutsession.New(params)
	if err != nil {
		return nil, err
	}

	if err := verifyLaunchCheckoutSession(
		session,
		customerID,
		requestID,
		authorization,
		expiresAt,
	); err != nil {
		return nil, err
	}

	record := &CheckoutSessionRecord{
		PurchaseStripePriceID: plan.StripePriceID,
		UserID:                userID,
		PlanID:                plan.ID,
		StripeSessionID:       session.ID,
		StripeCustomerID:      customerID,
		Status:                "created",
	}

	if err := repository.SaveLaunchCheckoutSubmission(
		ctx,
		requestID,
		coupon.ID,
		record,
	); err != nil {
		return nil, err
	}

	if err := validateCheckoutRelease(
		ctx,
		s.repo.GetPlanByID,
		plan.ID,
		plan.StripePriceID,
	); err != nil {
		return nil, err
	}

	return &CheckoutSessionResponse{
		URL:       session.URL,
		SessionID: session.ID,
	}, nil
}
