package bookings

import (
	"context"
	"log"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func (s *Service) SetCompanyPlacementCounter(
	counter CompanyPlacementCounter,
) {
	s.companyPlacementCounter = counter
}

func (s *Service) awardCompanyPlacementMilestone(
	ctx context.Context,
	booking *Booking,
) {
	if booking == nil ||
		booking.ProviderCompanyID == nil ||
		*booking.ProviderCompanyID == 0 ||
		s.xpMilestoneAwarder == nil ||
		s.companyPlacementCounter == nil {
		return
	}

	companyID := *booking.ProviderCompanyID

	count, err := s.companyPlacementCounter.
		CountCompanyCompletedPlacements(ctx, companyID)

	if err != nil {
		log.Printf(
			"Company placement count failed for company %d: %v",
			companyID,
			err,
		)
		return
	}

	if count < 1 {
		return
	}

	_, err = s.xpMilestoneAwarder.AwardMilestone(
		ctx,
		reputationdomain.XPActorCompany,
		companyID,
		reputationdomain.XPFirstPlacementCompleted,
	)

	if err != nil {
		log.Printf(
			"Company placement XP failed for company %d: %v",
			companyID,
			err,
		)
	}
}
