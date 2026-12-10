package profiles

import (
	"context"
	"log"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type ProfileXPMilestoneAwarder interface {
	AwardMilestone(
		ctx context.Context, actorType reputationdomain.XPActorType,
		actorID uint, event reputationdomain.XPEvent,
	) (bool, error)
}

func (s *Service) SetXPMilestoneAwarder(awarder ProfileXPMilestoneAwarder,
) {
	s.xpMilestoneAwarder = awarder
}

// CheckAndAwardProfileCompletion evalutes the existing profile
// strength rules and awards XP only when all requirements are met.
//
// The XP ledger enforces one award per cleaner.
func (s *Service) CheckAndAwardProfileCompletion(
	ctx context.Context, userID uint,
) {
	if userID == 0 || s.xpMilestoneAwarder == nil {
		return
	}

	strength, err := s.GetMyProfileStrength(ctx, userID)
	if err != nil {
		log.Printf(
			"profiles XP strength check failed for user %d: %v",
			userID,
			err,
		)
		return
	}

	if strength == nil || !strength.IsComplete {
		return
	}

	_, err = s.xpMilestoneAwarder.AwardMilestone(
		ctx,
		reputationdomain.XPActorCleaner,
		userID,
		reputationdomain.XPProfileCompleted,
	)
	if err != nil {
		log.Printf(
			"profile completion XP failed for user %d: %v",
			userID,
			err,
		)
	}
}
