package bookings

import (
	"context"
	"time"
)

type Repository interface {
	Create(ctx context.Context, booking *Booking) error
	GetByID(ctx context.Context, id uint) (*Booking, error)
	ListByUserID(ctx context.Context, userID uint) ([]Booking, error)
	UpdateStatus(ctx context.Context, bookingID uint, status string) error
	Complete(ctx context.Context, bookingID uint, status string) error
	CompleteWithJobTransaction(ctx context.Context, bookingID uint, jobID uint, cleanerID uint) error
	Cancel(ctx context.Context, bookingID uint, cancelledBy uint, reason string) error
	GetUserEmail(ctx context.Context, userID uint) (string, error)
	Close(ctx context.Context, bookingID uint, rating int, wouldHireAgain bool, comment string) error
	MarkJobCompleted(ctx context.Context, jobID uint) error
	MarkApplicationAccepted(ctx context.Context, applicationID uint) error
	CloseWithTransaction(ctx context.Context, transaction CloseBookingTransaction) error
	HasScheduleConflict(ctx context.Context, cleanerID uint, startAt time.Time, endAt time.Time, excludeBookingID uint) (bool, error)

	ReportNoShow(ctx context.Context, bookingID uint, reportedBy uint, reason string) error
	RespondToNoShow(ctx context.Context, bookingID uint, response string) error
	ReviewNoShow(ctx context.Context, bookingID uint, reviewedBy uint, decision string, note string) error

	CountConfirmedNoShows(ctx context.Context, cleanerID uint, since time.Time) (int, error)
	ListUpcomingForReminders(ctx context.Context, now time.Time, horizon time.Time) ([]Booking, error)

	Mark24HourReminderSent(ctx context.Context, bookingID uint, sentAt time.Time) error
	Mark2HourReminderSent(ctx context.Context, bookingID uint, sentAt time.Time) error

	ConfirmWithProvider(ctx context.Context, bookingID uint, providerCompanyID *uint) error
}
