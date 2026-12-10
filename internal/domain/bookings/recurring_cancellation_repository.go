package bookings

import "context"

// CancelRecurringSeriesParams contains the information required to
// cancel future appointments belonging to a recurring booking series.
type CancelRecurringSeriesParams struct {
	SeriesID uint
	UserID   uint
	Role     string
	Reason   string
}

// CancelRecurringSeriesResult describes the committed cancellation.
type CancelledRecurringOccurrence struct {
	BookingID      uint   `json:"booking_id"`
	PreviousStatus string `json:"previous_status"`
}

type CancelRecurringSeriesResult struct {
	ClientID          uint                           `json:"-"`
	CleanerID         uint                           `json:"-"`
	SeriesID          uint                           `json:"series_id"`
	CancelledBookings int                            `json:"cancelled_bookings"`
	Status            string                         `json:"status"`
	Occurrences       []CancelledRecurringOccurrence `json:"-"`
}

// RecurringBookingCancellationRepository performs series cancellation
// atomically and enforces ownership using persisted database records.
type RecurringBookingCancellationRepository interface {
	CancelRecurringSeries(
		ctx context.Context,
		params CancelRecurringSeriesParams,
	) (*CancelRecurringSeriesResult, error)
}
