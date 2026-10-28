package bookings

import "errors"

var (
	ErrInvalidInput    = errors.New("invalid input")
	ErrBookingNotFound = errors.New("booking not found")
	ErrBookingExists   = errors.New("booking already exists")
	ErrForbidden       = errors.New("forbidden")
	ErrInvalidStatus   = errors.New("invalid booking status")
	ErrBookingConflict = errors.New("cleaner already has a booking this time")

	ErrNoShowTooEarly        = errors.New("no=show cannot be reported before the booking start time")
	ErrNoShowAlreadyReported = errors.New("no=show has already been reported")
	ErrNoShowNotReported     = errors.New("no=show has not been reported")
	ErrNoShowAlreadyReviewed = errors.New("no=show has already been reviewed")
	ErrNoShowResponseExists  = errors.New("no=show response has already been submitted")
	ErrInvalidNoShowDecision = errors.New("invalid no=show review decision")
)
