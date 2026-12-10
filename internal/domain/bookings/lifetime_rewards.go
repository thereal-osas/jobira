package bookings

import (
	"context"
	"log"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

const lifetimeBookingRewardsReleased = false

type lifetimeBookingAwarder interface {
	AwardConfirmedBooking(
		context.Context,
		reputationdomain.LifetimeBookingReward,
	) error
}

type lifetimeRepeatBookingLookup interface {
	IsLifetimeRepeatBooking(context.Context, uint) (bool, error)
}

func (r *SQLRepository) IsLifetimeRepeatBooking(
	ctx context.Context,
	bookingID uint,
) (bool, error) {
	var repeat bool

	err := r.db.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM repeat_booking_requests
            WHERE new_booking_id=$1
        )
    `, bookingID).Scan(&repeat)

	return repeat, err
}

func (s *Service) awardLifetimeBookingRewards(
	ctx context.Context,
	booking *Booking,
	rating int,
) {
	if !lifetimeBookingRewardsReleased || booking == nil {
		return
	}

	awarder, ok := s.xpMilestoneAwarder.(lifetimeBookingAwarder)

	if !ok || s.confirmedBookingCounter == nil {
		return
	}

	lookup, ok := s.repo.(lifetimeRepeatBookingLookup)

	if !ok {
		return
	}

	repeat, err := lookup.IsLifetimeRepeatBooking(ctx, booking.ID)

	if err != nil {
		log.Printf("Lifetime repeat booking lookup failed: %v", err)
		return
	}

	count, err := s.confirmedBookingCounter.
		CountClientConfirmedBookings(ctx, booking.CleanerID)

	if err != nil {
		log.Printf("Lifetime booking count failed: %v", err)
		return
	}

	input := reputationdomain.LifetimeBookingReward{
		ActorType:         reputationdomain.XPActorCleaner,
		ActorID:           booking.CleanerID,
		BookingID:         booking.ID,
		ClientConfirmed:   true,
		Rating:            rating,
		RepeatBooking:     repeat,
		CompletedBookings: int64(count),
	}

	if err := awarder.AwardConfirmedBooking(ctx, input); err != nil {
		log.Printf("Lifetime cleaner booking reward failed: %v", err)
	}

	if booking.ProviderCompanyID == nil ||
		*booking.ProviderCompanyID == 0 ||
		s.companyPlacementCounter == nil {
		return
	}

	companyID := *booking.ProviderCompanyID

	companyCount, err := s.companyPlacementCounter.
		CountCompanyCompletedPlacements(ctx, companyID)

	if err != nil {
		log.Printf("Lifetime company booking count failed: %v", err)
		return
	}

	input.ActorType = reputationdomain.XPActorCompany
	input.ActorID = companyID
	input.CompletedBookings = int64(companyCount)

	if err := awarder.AwardConfirmedBooking(ctx, input); err != nil {
		log.Printf("Lifetime company booking reward failed: %v", err)
	}
}
