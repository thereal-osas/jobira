package reputation

import (
	"context"
	"fmt"
)

const (
	XPCompletedBooking       XPEvent = "completed_booking"
	XPPositiveVerifiedReview XPEvent = "positive_verified_review"
	XPRepeatBooking          XPEvent = "repeat_booking"
	XPPaidReferral           XPEvent = "successful_paid_referral"
	XPVerifiedCredential     XPEvent = "verified_credential"
	XPReliabilityMilestone   XPEvent = "reliability_milestone"

	XPBookings50   XPEvent = "completed_bookings_50"
	XPBookings100  XPEvent = "completed_bookings_100"
	XPBookings500  XPEvent = "completed_bookings_500"
	XPBookings1000 XPEvent = "completed_bookings_1000"
)

var lifetimeXPRewards = map[XPEvent]int{
	XPCompletedBooking:       5,
	XPPositiveVerifiedReview: 3,
	XPRepeatBooking:          3,
	XPPaidReferral:           2,
	XPVerifiedCredential:     5,
	XPReliabilityMilestone:   10,
	XPBookings50:             25,
	XPBookings100:            50,
	XPBookings500:            100,
	XPBookings1000:           250,
}

func LifetimeRewardForEvent(event XPEvent) (int, bool) {
	points, ok := lifetimeXPRewards[event]
	return points, ok
}

func CompletedBookingMilestones(completed int64) []XPEvent {
	events := make([]XPEvent, 0, 4)

	for _, milestone := range []struct {
		threshold int64
		event     XPEvent
	}{
		{50, XPBookings50},
		{100, XPBookings100},
		{500, XPBookings500},
		{1000, XPBookings1000},
	} {
		if completed >= milestone.threshold {
			events = append(events, milestone.event)
		}
	}

	return events
}

// AwardLifetimeEvent must only be called by a trusted
// backend workflow after validating the source event.
func (s *XPService) AwardLifetimeEvent(
	ctx context.Context,
	actorType XPActorType,
	actorID uint,
	event XPEvent,
	sourceID uint,
) (bool, error) {
	if !validXPActor(actorType, actorID) {
		return false, ErrInvalidXPActor
	}

	if _, ok := LifetimeRewardForEvent(event); !ok {
		return false, ErrInvalidXPEvent
	}

	// Paid referral rewards remain in the existing
	// commercial qualification system.
	// Never award them twice through the XP ledger.
	if event == XPPaidReferral {
		return false, ErrInvalidXPEvent
	}

	var sourceKey string

	switch event {
	case XPBookings50, XPBookings100,
		XPBookings500, XPBookings1000:
		sourceKey = fmt.Sprintf("milestone:%s", event)

	default:
		if sourceID == 0 {
			return false, ErrInvalidXPSource
		}

		sourceKey = fmt.Sprintf(
			"lifetime:%s:%d", event, sourceID,
		)
	}

	return s.repo.AwardXP(
		ctx, actorType, actorID, event, sourceKey,
	)
}
