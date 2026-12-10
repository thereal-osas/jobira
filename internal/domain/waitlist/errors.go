package waitlist

import "errors"

var (
	ErrInvalidEmail    = errors.New("enter a valid email address")
	ErrInvalidRole     = errors.New("role must be client, cleaner or company")
	ErrInvalidPostcode = errors.New("enter a UK postcode or postcode area, e.g. M1 or M1 1AE")
	ErrInvalidInput    = errors.New("invalid input")
	ErrNotFound        = errors.New("waitlist entry not found")
	ErrAlreadyJoined   = errors.New("email is already on the waitlist")
)
