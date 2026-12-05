package billing

import (
	"strings"
	"time"

	"github.com/stripe/stripe-go/v86"
)

func buildLaunchStripeCoupon(
	authorization launchInvoiceAuthorization,
	productID string,
	requestKey string,
	now time.Time,
) (*stripe.CouponParams, error) {
	if now.IsZero() ||
		authorization.BaseAmountPence <= 0 ||
		authorization.BaseAmountPence > 2147483647 ||
		authorization.DiscountAmountPence <= 0 ||
		authorization.DiscountEndsAt == nil ||
		!now.Before(*authorization.DiscountEndsAt) {
		return nil, ErrInvalidInput
	}

	expectedDiscount :=
		(authorization.BaseAmountPence*20 + 50) / 100

	if authorization.DiscountAmountPence != expectedDiscount ||
		authorization.PayableAmountPence !=
			authorization.BaseAmountPence-expectedDiscount {
		return nil, ErrInvalidInput
	}

	if !strings.HasPrefix(productID, "prod_") ||
		len(productID) <= 5 ||
		strings.ContainsAny(productID, " \t\r\n") ||
		strings.TrimSpace(requestKey) != requestKey ||
		requestKey == "" ||
		len(requestKey) > 200 {
		return nil, ErrInvalidInput
	}

	if authorization.DiscountEndsAt.Unix() <= now.Unix() {
		return nil, ErrInvalidInput
	}

	params := &stripe.CouponParams{
		AmountOff: stripe.Int64(
			authorization.DiscountAmountPence,
		),
		Currency:       stripe.String("gbp"),
		Duration:       stripe.String("once"),
		MaxRedemptions: stripe.Int64(1),
		RedeemBy: stripe.Int64(
			authorization.DiscountEndsAt.Unix(),
		),
		Name: stripe.String("Jobira launch discount"),
		AppliesTo: &stripe.CouponAppliesToParams{
			Products: []*string{
				stripe.String(productID),
			},
		},
		Metadata: map[string]string{
			"purpose": "jobira_launch_discount",
		},
	}

	params.SetIdempotencyKey(
		"jobira-launch-coupon-" + requestKey,
	)

	return params, nil
}
