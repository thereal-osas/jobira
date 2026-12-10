package bookings

import "context"

// ScheduledBookingCreator provides atomic, buffer-aware creation
// for bookings with a scheduled start and end time.
//
// The existing Repository.Create contract remains unchanged.
type ScheduledBookingCreator interface {
	CreateScheduled(
		ctx context.Context,
		booking *Booking,
		bufferMinutes int,
	) error
}
