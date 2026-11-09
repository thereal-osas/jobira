package bookings

import (
	"context"
	"log"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type BookingXPMilestoneAwarder interface {
	AwardMilestone(ctx context.Context, actorType reputationdomain.XPActorType, actorID uint, event reputationdomain.XPEvent,
	) (bool, error)
}

type ConfirmedBookingCounter interface {
	CountClientConfirmedBookings(ctx context.Context, cleanerID uint) (int, error)
}

type RepeatClientCounter interface {
	CountRepeatClients(ctx context.Context, cleanerID uint) (int, error)
}

func (s *Service) SetXPMilestoneAwarder(
	awarder BookingXPMilestoneAwarder,
	counter ConfirmedBookingCounter,
) {
	s.xpMilestoneAwarder = awarder
	s.confirmedBookingCounter = counter
}

func (s *Service) awardBookingMilestones(
	ctx context.Context, cleanerID uint,
	rating int,
) {
	if s.xpMilestoneAwarder == nil ||
		s.confirmedBookingCounter == nil {
		return
	}

	count, err := s.confirmedBookingCounter.
		CountClientConfirmedBookings(ctx, cleanerID)

	if err != nil {
		log.Printf(
			"XP booking milestone count failed for cleaner %d: %v",
			cleanerID,
			err,
		)
		return
	}

	if count < 1 {
		return
	}

	// First successfully closed booking: +15 XP
	_, err = s.xpMilestoneAwarder.AwardMilestone(
		ctx,
		reputationdomain.XPActorCleaner,
		cleanerID,
		reputationdomain.XPFirstJob,
	)

	if err != nil {
		log.Printf(
			"XP first-job milestone failed for cleaner %d: %v",
			cleanerID,
			err,
		)
	}

	// A positive client rating: 10 XP, once per cleaner.
	if rating >= 4 && rating <= 5 {
		_, err = s.xpMilestoneAwarder.AwardMilestone(
			ctx,
			reputationdomain.XPActorCleaner,
			cleanerID,
			reputationdomain.XPFirstPositiveReview,
		)

		if err != nil {
			log.Printf(
				"XP positive-review milestone failed for cleaner %d: %v",
				cleanerID,
				err,
			)
		}
	}

	if s.RepeatClientCounter != nil {
		repeatCount, err := s.RepeatClientCounter.CountRepeatClients(
			ctx,
			cleanerID,
		)

		if err != nil {
			log.Printf(
				"XP repeat-client count failed for cleaner %d: %v",
				cleanerID,
				err,
			)
		} else if repeatCount > 0 {
			_, err = s.xpMilestoneAwarder.AwardMilestone(
				ctx,
				reputationdomain.XPActorCleaner,
				cleanerID,
				reputationdomain.XPFirstRepeatClient,
			)

			if err != nil {
				log.Printf(
					"XP repeat-client milestone failed for cleaner %d: %v",
					cleanerID,
					err,
				)
			}
		}
	}
}

func (s *Service) SetRepeatClientCounter(counter RepeatClientCounter) {
	s.RepeatClientCounter = counter
}
