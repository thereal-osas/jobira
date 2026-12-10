package bookings

import "context"

type CreateRecurringSeriesParams struct {
	ClientID        uint
	CleanerID       uint
	JobID           uint
	PropertyID      *uint
	ApplicationID   *uint
	HiringCompanyID *uint
	Frequency       string
	Timezone        string
	LocalStartTime  string
	DurationMinutes int
	StartsOn        string
	EndsOn          string
	BufferMinutes   int
	Slots           []RecurringScheduleSlot
}

type RecurringBookingRepository interface {
	CreateSeriesWithBookings(
		ctx context.Context,
		params CreateRecurringSeriesParams,
	) (*RecurringBookingSeriesResponse, error)
}
