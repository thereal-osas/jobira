package reputation

import "context"

type LifetimeBookingReward struct {
	ActorType         XPActorType
	ActorID           uint
	BookingID         uint
	ClientConfirmed   bool
	Rating            int
	RepeatBooking     bool
	CompletedBookings int64
}

func LifetimeBookingEvents(input LifetimeBookingReward) []XPEvent {
	events := make([]XPEvent, 0, 7)

	if !input.ClientConfirmed ||
		input.BookingID == 0 ||
		!validXPActor(input.ActorType, input.ActorID) ||
		input.CompletedBookings < 1 {
		return events
	}

	events = append(events, XPCompletedBooking)

	if input.Rating >= 4 && input.Rating <= 5 {
		events = append(events, XPPositiveVerifiedReview)
	}

	if input.RepeatBooking {
		events = append(events, XPRepeatBooking)
	}

	return append(
		events,
		CompletedBookingMilestones(input.CompletedBookings)...,
	)
}

func (s *XPService) AwardConfirmedBooking(
	ctx context.Context,
	input LifetimeBookingReward,
) error {
	for _, event := range LifetimeBookingEvents(input) {
		if _, err := s.AwardLifetimeEvent(
			ctx,
			input.ActorType,
			input.ActorID,
			event,
			input.BookingID,
		); err != nil {
			return err
		}
	}

	return nil
}
