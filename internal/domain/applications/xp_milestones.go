package applications

import (
	"context"
	"log"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func (s *Service) awardApplicationMilestones(ctx context.Context, cleanerID uint) {
	if s.XPMilestoneAwarder == nil {
		return
	}

	applications, err := s.repo.ListByCleanerID(
		ctx,
		cleanerID,
	)
	if err != nil {
		log.Printf(
			"XP application milestone lookup failed for cleaner %d: %v",
			cleanerID,
			err,
		)
		return
	}

	// Count distinct jobs avoid rewarding multiple
	// applicatoins to the same job.
	distinctJobs := make(map[uint]struct{})

	for _, application := range applications {
		if application.JobID == 0 {
			continue
		}

		distinctJobs[application.JobID] = struct{}{}
	}

	count := len(distinctJobs)

	award := func(event reputationdomain.XPEvent) {
		_, err := s.XPMilestoneAwarder.AwardMilestone(
			ctx,
			reputationdomain.XPActorCleaner,
			cleanerID,
			event,
		)
		if err != nil {
			log.Printf(
				"XP milestone %s failed for cleaner %d: %v",
				event,
				cleanerID,
				err,
			)
		}
	}

	if count >= 1 {
		award(reputationdomain.XPFirstApplication)
	}

	if count >= 3 {
		award(reputationdomain.XPThreeApplications)
	}
}
