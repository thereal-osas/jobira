package referrals

import "time"

const (
	permanentReferralDiscountPercentage = 20
	permanentReferralRewardMonths       = 1
	permanentReferralRewardPoints       = 2
)

type permanentReferralPricingInput struct {
	LaunchEnabled            bool
	LaunchStart              time.Time
	Now                      time.Time
	AccountFamily            string
	BillingInterval          string
	Tier                     string
	BasePricePence           int64
	WelcomeDiscountAvailable bool
	EarnedDiscountMonths     int64
}

type permanentReferralPricing struct {
	BasePricePence         int64
	DiscountPercentage     int
	DiscountAmountPence    int64
	PayablePence           int64
	WelcomeDiscountApplied bool
	EarnedDiscountApplied  bool
	EarnedMonthsToConsume  int64
}

func permanentReferralFamilyEligible(family string) bool {
	switch family {
	case "solo", "duo", "small_team", "company":
		return true
	default:
		return false
	}
}

func permanentReferralProgrammeActive(
	launchEnabled bool,
	launchStart time.Time,
	now time.Time,
) bool {
	if launchStart.IsZero() ||
		now.IsZero() ||
		now.Before(launchStart) {
		return false
	}

	// Disabling launch promotions does not
	// accelerate permanent referral activation.
	_ = launchEnabled

	return !now.Before(
		launchStart.UTC().AddDate(0, 4, 0),
	)
}

func resolvePermanentReferralPricing(
	input permanentReferralPricingInput,
) (permanentReferralPricing, error) {
	result := permanentReferralPricing{}

	if input.Now.IsZero() ||
		input.BasePricePence <= 0 ||
		input.BasePricePence > 2147483647 ||
		input.EarnedDiscountMonths < 0 ||
		(input.BillingInterval != "monthly" &&
			input.BillingInterval != "annual") ||
		(input.Tier != "standard" &&
			input.Tier != "premium") {
		return result, ErrInvalidInput
	}

	result.BasePricePence = input.BasePricePence
	result.PayablePence = input.BasePricePence

	if !permanentReferralProgrammeActive(
		input.LaunchEnabled,
		input.LaunchStart,
		input.Now,
	) {
		return result, nil
	}

	if !permanentReferralFamilyEligible(
		input.AccountFamily,
	) || input.BillingInterval != "monthly" {
		return result, nil
	}

	if input.WelcomeDiscountAvailable {
		result.WelcomeDiscountApplied = true
	} else if input.EarnedDiscountMonths > 0 {
		result.EarnedDiscountApplied = true
		result.EarnedMonthsToConsume = 1
	} else {
		return result, nil
	}

	result.DiscountPercentage =
		permanentReferralDiscountPercentage

	result.DiscountAmountPence =
		(input.BasePricePence*
			permanentReferralDiscountPercentage + 50) / 100

	result.PayablePence =
		result.BasePricePence -
			result.DiscountAmountPence

	return result, nil
}

type permanentReferralRewardDecision struct {
	AwardDiscountMonths  int64
	AwardPoints          int
	RevokeUnusedDiscount bool
	ReversePoints        int
}

func resolvePermanentReferralReward(
	launchStart time.Time,
	qualificationAt time.Time,
	referrerFamily string,
	referredFamily string,
	billingInterval string,
	qualification commercialReferralQualification,
) permanentReferralRewardDecision {
	result := permanentReferralRewardDecision{}

	if !permanentReferralProgrammeActive(
		false,
		launchStart,
		qualificationAt,
	) {
		return result
	}

	if !permanentReferralFamilyEligible(
		referrerFamily,
	) || !permanentReferralFamilyEligible(
		referredFamily,
	) {
		return result
	}

	if billingInterval != "monthly" {
		return result
	}

	if qualification.Qualifies &&
		qualification.PointsDelta ==
			permanentReferralRewardPoints &&
		!qualification.ReversePoints &&
		!qualification.RevokeFutureBenefits {

		result.AwardDiscountMonths =
			permanentReferralRewardMonths

		result.AwardPoints =
			permanentReferralRewardPoints

		return result
	}

	if !qualification.Qualifies &&
		qualification.ReversePoints &&
		qualification.RevokeFutureBenefits &&
		qualification.PointsDelta ==
			-permanentReferralRewardPoints {

		result.RevokeUnusedDiscount = true

		result.ReversePoints =
			-permanentReferralRewardPoints
	}

	return result
}
