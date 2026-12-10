package payg

import "strings"

const recruitmentPostingPricePence = 899

func commercialPostingAmount(
	baseAmount int,
	purpose string,
	listingType string,
) int {
	purpose = strings.ToLower(strings.TrimSpace(purpose))
	listingType = strings.ToLower(strings.TrimSpace(listingType))

	if purpose == "recruitment" && listingType == "job" {
		return recruitmentPostingPricePence
	}

	return baseAmount
}
