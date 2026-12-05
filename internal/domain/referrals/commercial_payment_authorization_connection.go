package referrals

import "time"

// Connects the verified billing request to the persistent
// payment authorization. No discount can be consumed using
// only a caller-supplied verification flag.
func validateCommercialAuthorizationConnection(
	request commercialVerifiedPaymentRequest,
) error {
	if request.Discount == nil {
		if request.PaidAuthorization != nil ||
			request.DiscountAuthorizationVerified {
			return errCommercialDiscountBinding
		}

		return nil
	}

	if request.PaidAuthorization == nil ||
		!request.DiscountAuthorizationVerified ||
		!request.PaidAuthorization.Verified {
		return errCommercialDiscountBinding
	}

	discount := request.Discount
	authorization := request.PaidAuthorization
	payment := request.Payment
	authorizedPayment := authorization.Payment

	if discount.RewardID == 0 ||
		authorization.RewardID != discount.RewardID ||
		authorization.RequestID != discount.ReservationKey ||
		!commercialReservationPattern.MatchString(
			authorization.RequestID,
		) ||
		!commercialCouponPattern.MatchString(
			authorization.CouponID,
		) ||
		!validCommercialPaymentID(
			authorization.ProductID, "prod_",
		) ||
		authorization.BaseAmountPence != discount.BasePricePence ||
		authorization.DiscountAmountPence != discount.DiscountAmountPence ||
		discount.BeneficiaryUserID != payment.UserID ||
		discount.InvoiceID != payment.InvoiceID ||
		discount.AmountPaidPence != payment.AmountPaidPence {
		return errCommercialDiscountBinding
	}

	if authorizedPayment.UserID != payment.UserID ||
		authorizedPayment.PlanID != payment.PlanID ||
		authorizedPayment.InvoiceID != payment.InvoiceID ||
		authorizedPayment.CustomerID != payment.CustomerID ||
		authorizedPayment.SubscriptionID != payment.SubscriptionID ||
		authorizedPayment.PriceID != payment.PriceID ||
		authorizedPayment.AccountFamily != payment.AccountFamily ||
		authorizedPayment.BillingInterval != payment.BillingInterval ||
		authorizedPayment.Currency != payment.Currency ||
		authorizedPayment.AmountPaidPence != payment.AmountPaidPence ||
		payment.PaidAt.IsZero() ||
		!authorizedPayment.PaidAt.UTC().Truncate(time.Second).Equal(
			payment.PaidAt.UTC().Truncate(time.Second),
		) ||
		!discount.PaidAt.UTC().Truncate(time.Second).Equal(
			payment.PaidAt.UTC().Truncate(time.Second),
		) {
		return errCommercialDiscountBinding
	}

	return nil
}
