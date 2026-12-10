package bookings

import (
	"errors"
	"testing"

	"github.com/lib/pq"
)

func TestMapBookingConfirmationError_ExclusionViolation(t *testing.T) {
	dbErr := &pq.Error{
		Code:       pq.ErrorCode("23P01"),
		Constraint: "bookings_cleaner_no_overlap",
	}

	err := mapBookingConfirmationError(dbErr)

	if !errors.Is(err, ErrBookingConflict) {
		t.Fatalf("expected ErrBookingConflict, got %v", err)
	}
}

func TestMapBookingConfirmationError_UnrelatedConstraint(t *testing.T) {
	dbErr := &pq.Error{
		Code:       pq.ErrorCode("23P01"),
		Constraint: "another_exclusion_constraint",
	}

	err := mapBookingConfirmationError(dbErr)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected original database error, got %v", err)
	}
}

func TestMapBookingConfirmationError_UnrelatedDatabaseError(t *testing.T) {
	dbErr := &pq.Error{
		Code:       pq.ErrorCode("23505"),
		Constraint: "some_unique_constraint",
	}

	err := mapBookingConfirmationError(dbErr)

	if !errors.Is(err, dbErr) {
		t.Fatalf("expected original database error, got %v", err)
	}
}

func TestMapBookingConfirmationError_GenericError(t *testing.T) {
	expected := errors.New("database unavailable")

	err := mapBookingConfirmationError(expected)

	if !errors.Is(err, expected) {
		t.Fatalf("expected original error, got %v", err)
	}
}

func TestMapBookingConfirmationError_Nil(t *testing.T) {
	if err := mapBookingConfirmationError(nil); err != nil {
		t.Fatalf("expected nil, got %v", err)
	}
}
