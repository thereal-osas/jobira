package referrals

import (
	"context"
	"time"
)

// CommercialBillingPayment is an internal server-to-server
// contract. It must never be populated from an HTTP request.
type CommercialBillingPayment struct {
	Payment                CommercialSubscriptionPayment
	FirstPaidInvoiceID     string
	PaymentHistoryVerified bool
	LaunchStart            time.Time
	LaunchEnabled          bool
	PaidAuthorization      *CommercialPaidAuthorizationEvidence
}

type CommercialBillingPaymentResult = commercialVerifiedPaymentResult

func buildCommercialBillingTransactionRequest(
	request CommercialBillingPayment,
) (commercialVerifiedPaymentRequest, error) {
	result := commercialVerifiedPaymentRequest{
		Payment:                request.Payment,
		FirstPaidInvoiceID:     request.FirstPaidInvoiceID,
		PaymentHistoryVerified: request.PaymentHistoryVerified,
		LaunchStart:            request.LaunchStart,
		LaunchEnabled:          request.LaunchEnabled,
	}

	if request.PaidAuthorization == nil {
		return result, nil
	}

	authorization := *request.PaidAuthorization

	result.PaidAuthorization = &authorization
	result.DiscountAuthorizationVerified = authorization.Verified

	result.Discount = &commercialDiscountConsumption{
		RewardID:            authorization.RewardID,
		BeneficiaryUserID:   request.Payment.UserID,
		ReservationKey:      authorization.RequestID,
		InvoiceID:           request.Payment.InvoiceID,
		BasePricePence:      authorization.BaseAmountPence,
		DiscountAmountPence: authorization.DiscountAmountPence,
		AmountPaidPence:     request.Payment.AmountPaidPence,
		PaidAt:              request.Payment.PaidAt,
	}

	if err := validateCommercialAuthorizationConnection(
		result,
	); err != nil {
		return commercialVerifiedPaymentRequest{}, err
	}

	return result, nil
}

func (r *SQLRepository) ProcessVerifiedBillingPayment(
	ctx context.Context,
	request CommercialBillingPayment,
) (CommercialBillingPaymentResult, error) {
	transactionRequest, err :=
		buildCommercialBillingTransactionRequest(request)

	if err != nil {
		return CommercialBillingPaymentResult{}, err
	}

	return r.processCommercialVerifiedPayment(
		ctx, transactionRequest,
	)
}
