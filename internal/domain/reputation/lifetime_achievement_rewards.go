package reputation

import (
	"context"
	"strings"
)

func LifetimeCredentialSource(credential string) uint {
	switch strings.ToLower(strings.TrimSpace(credential)) {
	case "id":
		return 1
	case "right_to_work":
		return 2
	case "dbs":
		return 3
	case "utr":
		return 4
	case "public_liability_insurance":
		return 5
	default:
		return 0
	}
}

func (s *XPService) AwardVerifiedCredential(
	ctx context.Context,
	actorType XPActorType,
	actorID uint,
	credential string,
) (bool, error) {
	sourceID := LifetimeCredentialSource(credential)

	if sourceID == 0 {
		return false, ErrInvalidXPSource
	}

	return s.AwardLifetimeEvent(
		ctx,
		actorType,
		actorID,
		XPVerifiedCredential,
		sourceID,
	)
}

func LifetimeReliabilityEligible(
	reputation *CleanerReputation,
) bool {
	return reputation != nil &&
		calculateHighlyReliableAchievement(reputation).Earned
}

func (s *XPService) AwardReliabilityAchievement(
	ctx context.Context,
	reputation *CleanerReputation,
) (bool, error) {
	if !LifetimeReliabilityEligible(reputation) {
		return false, nil
	}

	return s.AwardLifetimeEvent(
		ctx,
		XPActorCleaner,
		reputation.CleanerID,
		XPReliabilityMilestone,
		1,
	)
}
