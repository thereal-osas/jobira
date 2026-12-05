package reputation

import (
	"context"
	"fmt"
)

const lifetimeReliabilityRewardsReleased = false

func (s *Service) awardLifetimeReliability(
	ctx context.Context,
	reputation *CleanerReputation,
) error {
	if !lifetimeReliabilityRewardsReleased {
		return nil
	}

	if !LifetimeReliabilityEligible(reputation) {
		return nil
	}

	repo, ok := s.repo.(XPRepository)
	if !ok {
		return fmt.Errorf("reliability XP repository unavailable")
	}

	xp := NewXPService(repo)

	_, err := xp.AwardReliabilityAchievement(
		ctx, reputation,
	)

	if err != nil {
		return fmt.Errorf(
			"persist reliability achievement: %w", err,
		)
	}

	return nil
}
