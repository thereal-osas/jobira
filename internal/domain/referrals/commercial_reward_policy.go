package referrals

import "strings"

const (
	commercialReferralRewardType       = "credit"
	commercialReferralRewardValuePence = 0

	commercialReferralDiscountPercentage = 20
	commercialPaidReferralPoints         = 2
)

// The legacy credit label is retained solely for
// database compatibility. It carries no monetary value.
//
// Actual commercial benefits must be granted by
// verified payment qualification, not code creation.
func resolveCommercialReferralReward(
	requestedType string,
	requestedValue int,
	maxUses int,
) (string, int, error) {
	requestedType = strings.TrimSpace(requestedType)

	if maxUses < 0 {
		return "", 0, ErrInvalidInput
	}

	if requestedValue != 0 {
		return "", 0, ErrInvalidInput
	}

	switch requestedType {
	case "", commercialReferralRewardType:
		return commercialReferralRewardType,
			commercialReferralRewardValuePence,
			nil

	default:
		return "", 0, ErrInvalidRewardType
	}
}
