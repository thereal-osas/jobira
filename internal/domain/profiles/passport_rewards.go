package profiles

const (
	PassportExperienceMaxXP = 5
	PassportReferencesMaxXP = 5
	PassportPortfolioMaxXP  = 5
	PassportHistoricalMaxXP = 15
)

type PassportExperienceAward struct {
	Badge string `json:"badge"`
	XP    int    `json:"xp"`
}

type PassportHistoricalRewards struct {
	ExperienceXP      int    `json:"experience_xp"`
	ReferencesXP      int    `json:"references_xp"`
	PortfolioXP       int    `json:"portfolio_xp"`
	TotalXP           int    `json:"total_xp"`
	ExperienceBadge   string `json:"experience_badge"`
	ReferenceVerified bool   `json:"reference_verified"`
	PortfolioVerified bool   `json:"portfolio_verified"`
	HighlyRecommended bool   `json:"highly_recommended"`
}

func ResolvePassportExperience(
	verifiedYears int,
) PassportExperienceAward {
	switch {
	case verifiedYears >= 16:
		return PassportExperienceAward{
			Badge: "Highly Experienced Professional",
			XP:    5,
		}
	case verifiedYears >= 10:
		return PassportExperienceAward{
			Badge: "Senior Professional",
			XP:    4,
		}
	case verifiedYears >= 6:
		return PassportExperienceAward{
			Badge: "Experienced Professional",
			XP:    3,
		}
	case verifiedYears >= 3:
		return PassportExperienceAward{
			Badge: "Experienced Cleaner",
			XP:    2,
		}
	case verifiedYears >= 1:
		return PassportExperienceAward{
			Badge: "Established Cleaner",
			XP:    1,
		}
	default:
		return PassportExperienceAward{}
	}
}

func capPassportReward(value, maximum int) int {
	if value < 0 {
		return 0
	}

	if value > maximum {
		return maximum
	}

	return value
}

func ResolvePassportHistoricalRewards(
	verifiedYears int,
	verifiedReferences int,
	positiveVerifiedReferences int,
	verifiedPortfolioProjects int,
) PassportHistoricalRewards {
	experience := ResolvePassportExperience(verifiedYears)

	if verifiedReferences < 0 {
		verifiedReferences = 0
	}

	if positiveVerifiedReferences < 0 {
		positiveVerifiedReferences = 0
	}

	if positiveVerifiedReferences > verifiedReferences {
		positiveVerifiedReferences = verifiedReferences
	}

	referencesXP := capPassportReward(
		verifiedReferences,
		PassportReferencesMaxXP,
	)

	portfolioXP := capPassportReward(
		verifiedPortfolioProjects,
		PassportPortfolioMaxXP,
	)

	return PassportHistoricalRewards{
		ExperienceXP:      experience.XP,
		ReferencesXP:      referencesXP,
		PortfolioXP:       portfolioXP,
		TotalXP:           experience.XP + referencesXP + portfolioXP,
		ExperienceBadge:   experience.Badge,
		ReferenceVerified: verifiedReferences >= 3,
		PortfolioVerified: verifiedPortfolioProjects >= 5,
		HighlyRecommended: positiveVerifiedReferences >= 5,
	}
}

func PassportHistoricalRewardEligible(
	accountFamily string,
) bool {
	switch accountFamily {
	case "solo", "duo", "small_team", "company":
		return true
	default:
		return false
	}
}

type PassportEvidenceKind string

const (
	PassportWorkPhoto   PassportEvidenceKind = "work_photo"
	PassportWorkVideo   PassportEvidenceKind = "work_video"
	PassportAIPromotion PassportEvidenceKind = "ai_promotion"
)

func PassportEvidenceRewardEligible(
	kind PassportEvidenceKind,
	verified bool,
) bool {
	if !verified {
		return false
	}

	switch kind {
	case PassportWorkPhoto, PassportWorkVideo:
		return true
	default:
		return false
	}
}
