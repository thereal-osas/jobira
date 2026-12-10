package bookings

import "time"

type Booking struct {
	ID                 uint       `json:"id"`
	JobID              uint       `json:"job_id"`
	PropertyID         *uint      `json:"property_id,omitempty"`
	ApplicationID      *uint      `json:"application_id"`
	ClientID           uint       `json:"client_id"`
	CleanerID          uint       `json:"cleaner_id"`
	Status             string     `json:"status"`
	ScheduledAt        *time.Time `json:"scheduled_at"`
	ScheduledEndAt     *time.Time `json:"scheduled_end_at"`
	Reminder24hSentAt  *time.Time `json:"reminder_24h_sent_at,omitempty"`
	Reminder2hSentAt   *time.Time `json:"reminder_2h_sent_at,omitempty"`
	CompletedAt        *time.Time `json:"completed_at"`
	CancelledAt        *time.Time `json:"cancelled_at"`
	CancellationReason string     `json:"cancellation_reason"`
	CancelledBy        *uint      `json:"cancelled_by,omitempty"`

	HiringCompanyID   *uint `json:"hiring_company_id,omitempty"`
	ProviderCompanyID *uint `json:"provider_company_id,omitempty"`

	NoShowStatus      string     `json:"no_show_status"`
	NoShowReportedBy  *uint      `json:"no_show_reported_by,omitempty"`
	NoShowReportedAt  *time.Time `json:"no_show_reported_at,omitempty"`
	NoShowReason      string     `json:"no_show_reason"`
	NoShowResponse    string     `json:"no_show_response"`
	NoShowRespondedAt *time.Time `json:"no_show_responded_at,omitempty"`
	NoShowReviewedBy  *uint      `json:"no_show_reviewed_by,omitempty"`
	NoShowReviewedAt  *time.Time `json:"no_show_reviewed_at,omitempty"`
	NoShowReviewNote  string     `json:"no_show_review_note"`

	CreatedAt                 time.Time  `json:"created_at"`
	UpdatedAt                 time.Time  `json:"updated_at"`
	ClosedAt                  *time.Time `json:"closed_at"`
	ClosureStatus             string     `json:"closure_status"`
	ClosureComment            string     `json:"closure_comment"`
	ClientConfirmedCompletion bool       `json:"client_confirmed_completion"`
	ClientWouldHireAgain      *bool      `json:"client_would_hire_again"`
	ClientRating              *int       `json:"client_rating"`
}

type CloseBookingTransaction struct {
	BookingID           uint
	JobID               uint
	ClientID            uint
	CleanerID           uint
	Rating              int
	WouldHireAgain      bool
	Comment             string
	AddToFavourites     bool
	SetAsPreferred      bool
	ChangedBy           uint
	PreviousStatus      string
	NotificationTitle   string
	NotificationMessage string
}
