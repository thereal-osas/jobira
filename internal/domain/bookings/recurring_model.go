package bookings

import "time"

type RecurringBookingSeries struct {
	ID              uint      `json:"id"`
	ClientID        uint      `json:"client_id"`
	CleanerID       uint      `json:"cleaner_id"`
	JobID           uint      `json:"job_id"`
	PropertyID      *uint     `json:"property_id,omitempty"`
	ApplicationID   *uint     `json:"application_id,omitempty"`
	Frequency       string    `json:"frequency"`
	Timezone        string    `json:"timezone"`
	LocalStartTime  string    `json:"local_start_time"`
	DurationMinutes int       `json:"duration_minutes"`
	StartsOn        string    `json:"starts_on"`
	EndsOn          string    `json:"ends_on"`
	Status          string    `json:"status"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
}

type CreateRecurringBookingRequest struct {
	JobID           uint   `json:"job_id"`
	ApplicationID   *uint  `json:"application_id,omitempty"`
	CleanerID       uint   `json:"cleaner_id"`
	Frequency       string `json:"frequency"`
	Timezone        string `json:"timezone"`
	LocalStartTime  string `json:"local_start_time"`
	DurationMinutes int    `json:"duration_minutes"`
	StartsOn        string `json:"starts_on"`
	EndsOn          string `json:"ends_on"`
}

type RecurringBookingOccurrence struct {
	BookingID      uint      `json:"booking_id"`
	SeriesID       uint      `json:"series_id"`
	PropertyID     *uint     `json:"property_id,omitempty"`
	ScheduledAt    time.Time `json:"scheduled_at"`
	ScheduledEndAt time.Time `json:"scheduled_end_at"`
	Status         string    `json:"status"`
}

type RecurringBookingSeriesResponse struct {
	Series      RecurringBookingSeries       `json:"series"`
	Occurrences []RecurringBookingOccurrence `json:"occurrences"`
}
