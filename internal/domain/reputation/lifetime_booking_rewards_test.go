package reputation

import "testing"

func TestLifetimeBookingEligibility(t *testing.T) {
	for _, tc := range []struct {
		name      string
		confirmed bool
		rating    int
		repeat    bool
		completed int64
		bookingID uint
		actor     XPActorType
		expected  int
	}{
		{"unconfirmed", false, 5, true, 100, 1, XPActorCleaner, 0},
		{"completed", true, 0, false, 1, 1, XPActorCleaner, 1},
		{"positive_review", true, 5, false, 1, 1, XPActorCleaner, 2},
		{"negative_review", true, 2, false, 1, 1, XPActorCleaner, 1},
		{"repeat_booking", true, 5, true, 2, 1, XPActorCleaner, 3},
		{"fifty_bookings", true, 5, true, 50, 1, XPActorCleaner, 4},
		{"thousand_bookings", true, 5, true, 1000, 1, XPActorCleaner, 7},
		{"company_booking", true, 5, true, 100, 1, XPActorCompany, 5},
		{"missing_booking", true, 5, true, 100, 0, XPActorCleaner, 0},
		{"invalid_actor", true, 5, true, 100, 1, XPActorType("client"), 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			events := LifetimeBookingEvents(LifetimeBookingReward{
				ActorType:         tc.actor,
				ActorID:           1,
				BookingID:         tc.bookingID,
				ClientConfirmed:   tc.confirmed,
				Rating:            tc.rating,
				RepeatBooking:     tc.repeat,
				CompletedBookings: tc.completed,
			})

			if len(events) != tc.expected {
				t.Fatalf(
					"events=%v expected count=%d",
					events, tc.expected,
				)
			}
		})
	}
}
