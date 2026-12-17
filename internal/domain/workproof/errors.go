package wokrproof

import (
	"errors"
	"fmt"
)

var (
	ErrInvalidInput = errors.New(
		"invalid input",
	)

	ErrInvalidPhotoURL = fmt.Errorf(
		"%w: the photo link must start with https://",
		ErrInvalidInput,
	)

	ErrBookingNotFound = errors.New(
		"booking not found",
	)

	ErrProofNotFound = errors.New(
		"work proof not found",
	)

	ErrForbidden = errors.New(
		"forbidden",
	)

	ErrInvalidProofType = errors.New(
		"invalid proof type",
	)

	ErrProofLimitReached = errors.New(
		"work proof photo limit reached",
	)

	ErrBookingNotEligible = errors.New(
		"booking is not eligible for work proof",
	)
)
