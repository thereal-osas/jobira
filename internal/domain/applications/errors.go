package applications

import "errors"

var (
	ErrInvalidInput                 = errors.New("invalid input")
	ErrApplicationNotFound          = errors.New("application not found")
	ErrAlreadyApplied               = errors.New("you have already applied to this job")
	ErrCannotApplyToOwnJob          = errors.New("you cannot apply to your own job")
	ErrForbidden                    = errors.New("forbidden")
	ErrInvalidApplicationStatus     = errors.New("invalid application status")
	ErrJobNotOpen                   = errors.New("job is not open for applications")
	ErrApplicationCannotBeWithdrawn = errors.New("application cannot be withdrawn")
	ErrInvalidApplicationTransition = errors.New("invalid application status transition")
	ErrRightToWorkRequired          = errors.New("right-to-work verification required")
	ErrVerificationUnavailable      = errors.New("verification service unavailable")
)
