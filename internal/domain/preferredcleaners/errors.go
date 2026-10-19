package preferredcleaners

import "errors"

var (
	ErrInvalidInput             = errors.New("invalid input")
	ErrAlreadyPreferred         = errors.New("cleaner already preferred")
	ErrCleanerBlocked           = errors.New("cannot prefer blocked cleaner")
	ErrPreferredCleanerNotFound = errors.New("preferred cleaner not found")
	ErrAlreadyExists            = errors.New("Already exists")
)
