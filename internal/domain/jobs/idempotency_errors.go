package jobs

import "errors"

var ErrIdempotencyConflict = errors.New(
	"idempotency key already used for a different job request",
)
