package billing

import (
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/referrals"
)

type commercialPaymentSelection string

const (
	commercialPaymentOrdinary commercialPaymentSelection = "ordinary"
	commercialPaymentLaunch   commercialPaymentSelection = "launch"
	commercialPaymentReferral commercialPaymentSelection = "referral"
)

func selectCommercialPayment(
	released bool,
	permanentActive bool,
	launchDiscountPence int64,
	accountFamily string,
	billingInterval string,
) commercialPaymentSelection {
	if launchDiscountPence > 0 {
		return commercialPaymentLaunch
	}

	if !released ||
		!permanentActive ||
		billingInterval != "monthly" {
		return commercialPaymentOrdinary
	}

	switch accountFamily {
	case "solo", "duo", "small_team", "company":
		return commercialPaymentReferral
	default:
		return commercialPaymentOrdinary
	}
}

func resolveCommercialReservationSelection(
	authorization *referrals.CommercialPaymentAuthorization,
	err error,
) (commercialPaymentSelection, error) {
	if err != nil {
		if authorization == nil &&
			errors.Is(err, referrals.ErrCommercialDiscountNotAvailable) {
			return commercialPaymentOrdinary, nil
		}

		return "", err
	}

	if authorization == nil ||
		authorization.RewardID == 0 ||
		authorization.RequestID == "" {
		return "", ErrWebhookInvalid
	}

	return commercialPaymentReferral, nil
}
