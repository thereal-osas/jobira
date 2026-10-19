package users

import "errors"

var (
	ErrInvalidInput             = errors.New("invalid input")
	ErrSuspensionReasonRequired = errors.New("suspension reason is required")
	ErrCannotSuspendSelf        = errors.New("admin cannot suspend their own account")
	ErrUserAlreadySuspended     = errors.New("user is already suspended")
	ErrUserAlreadyActive        = errors.New("user is already active")
)
