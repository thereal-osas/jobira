package verifications

import "errors"

var (
	ErrInvalidInput                = errors.New("invalid input")
	ErrVerificationNotFound        = errors.New("verification request not found")
	ErrInvalidVerificationType     = errors.New("invalid verification type")
	ErrForbidden                   = errors.New("forbidden")
	ErrInValidVerificationStatus   = errors.New("invalid verification status")
	ErrVerificationAlreadyReviewed = errors.New("verification request has already been reviewed")
	ErrVerificationExpired         = errors.New("verification evidence has expired")
	ErrDocumentUnavailable         = errors.New("this request has no stored document")
	ErrDocumentStorageUnavailable  = errors.New("document storage isn't set up")
)
