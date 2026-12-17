package auth

import "errors"

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrEmailAlreadyInUse  = errors.New("email already in use")
	ErrInvalidInput       = errors.New("invalid input")
	ErrInvalidEmail       = errors.New("enter a valid email address")
	ErrInvalidName        = errors.New("name must be 100 characters or fewer")
	ErrPasswordLength     = errors.New("password must be between 8 and 72 characters")
	ErrAccountSuspended   = errors.New("account is suspended")
	ErrInvalidRole        = errors.New("role must be client or cleaner")
)
