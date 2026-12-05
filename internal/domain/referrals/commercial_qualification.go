package referrals

import (
	"strings"
	"time"
)

type commercialReferralPaymentEvidence struct {
	ReferrerID      uint
	ReferredUserID  uint
	InvoiceID       string
	CustomerID      string
	SubscriptionID  string
	Currency        string
	PaymentKind     string
	AmountPaidPence int64
	PaidAt          time.Time
	Verified        bool
	Paid            bool
	FullyRefunded   bool
	DisputeLost     bool
}

type commercialReferralQualification struct {
	Qualifies            bool
	ReversePoints        bool
	RevokeFutureBenefits bool
	PointsDelta          int
}

func validReferralStripeID(value, prefix string) bool {
	return strings.HasPrefix(value, prefix) &&
		len(value) > len(prefix) &&
		!strings.ContainsAny(value, " \t\r\n")
}

func resolveCommercialReferralQualification(
	evidence commercialReferralPaymentEvidence,
	qualifyingInvoiceID string,
	rewardActive bool,
	now time.Time,
) commercialReferralQualification {
	result := commercialReferralQualification{}

	if !evidence.Verified ||
		evidence.ReferrerID == 0 ||
		evidence.ReferredUserID == 0 ||
		evidence.ReferrerID == evidence.ReferredUserID ||
		!validReferralStripeID(evidence.InvoiceID, "in_") ||
		!validReferralStripeID(evidence.CustomerID, "cus_") ||
		!validReferralStripeID(evidence.SubscriptionID, "sub_") ||
		evidence.Currency != "gbp" ||
		evidence.PaymentKind != "subscription" ||
		evidence.AmountPaidPence <= 0 ||
		evidence.PaidAt.IsZero() ||
		now.IsZero() ||
		evidence.PaidAt.After(now) {
		return result
	}

	if qualifyingInvoiceID != "" {
		if rewardActive &&
			qualifyingInvoiceID == evidence.InvoiceID &&
			(evidence.FullyRefunded || evidence.DisputeLost) {
			result.ReversePoints = true
			result.RevokeFutureBenefits = true
			result.PointsDelta = -commercialPaidReferralPoints
		}

		return result
	}

	if rewardActive ||
		!evidence.Paid ||
		evidence.FullyRefunded ||
		evidence.DisputeLost {
		return result
	}

	result.Qualifies = true
	result.PointsDelta = commercialPaidReferralPoints

	return result
}

type commercialReferralPremiumPricing struct {
	BasePremiumPence       int64
	StandardPricePence     int64
	TierSavingPence        int64
	LaunchDiscountPence    int64
	PayablePence           int64
	ReferralBenefitApplied bool
	BenefitEndsAt          *time.Time
}

func resolveCommercialReferralPremiumPricing(
	launchEnabled bool,
	launchStart time.Time,
	now time.Time,
	billingInterval string,
	tier string,
	standardPricePence int64,
	premiumPricePence int64,
	qualifyingReferralActive bool,
) (commercialReferralPremiumPricing, error) {
	result := commercialReferralPremiumPricing{}

	if now.IsZero() ||
		standardPricePence <= 0 ||
		premiumPricePence < standardPricePence ||
		premiumPricePence > 2147483647 ||
		(billingInterval != "monthly" &&
			billingInterval != "annual") ||
		(tier != "standard" && tier != "premium") ||
		(launchEnabled && launchStart.IsZero()) {
		return result, ErrInvalidInput
	}

	result.BasePremiumPence = premiumPricePence
	result.StandardPricePence = standardPricePence

	base := standardPricePence

	if tier == "premium" {
		base = premiumPricePence
	}

	result.PayablePence = base

	if !launchEnabled ||
		billingInterval != "monthly" {
		return result, nil
	}

	discountStarts := launchStart.UTC().AddDate(0, 2, 0)
	discountEnds := launchStart.UTC().AddDate(0, 4, 0)

	if now.Before(discountStarts) ||
		!now.Before(discountEnds) {
		return result, nil
	}

	if tier == "premium" && qualifyingReferralActive {
		result.ReferralBenefitApplied = true
		result.TierSavingPence =
			premiumPricePence - standardPricePence

		base = standardPricePence
		result.BenefitEndsAt = &discountEnds
	}

	result.LaunchDiscountPence =
		(base*commercialReferralDiscountPercentage + 50) / 100

	result.PayablePence =
		base - result.LaunchDiscountPence

	return result, nil
}
