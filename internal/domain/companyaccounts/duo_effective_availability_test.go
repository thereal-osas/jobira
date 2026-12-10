package companyaccounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/availability"
)

type duoEffectiveFixture struct {
	validationErrors map[uint]error
	bufferErrors     map[uint]error
	conflictErrors   map[uint]error
	conflicts        map[uint]bool
	buffer           int
	checked          []uint
	conflictChecked  []uint
	conflictStart    time.Time
	conflictEnd      time.Time
}

func (f *duoEffectiveFixture) ValidateBookingSlot(
	ctx context.Context,
	id uint,
	start, end time.Time,
) error {
	f.checked = append(f.checked, id)
	return f.validationErrors[id]
}

func (f *duoEffectiveFixture) BookingBufferMinutes(
	ctx context.Context,
	id uint,
) (int, error) {
	return f.buffer, f.bufferErrors[id]
}

func (f *duoEffectiveFixture) HasScheduleConflict(
	ctx context.Context,
	id uint,
	start, end time.Time,
) (bool, error) {
	f.conflictChecked = append(
		f.conflictChecked, id,
	)

	f.conflictStart = start
	f.conflictEnd = end

	return f.conflicts[id], f.conflictErrors[id]
}

func TestEffectiveDuoAvailability(t *testing.T) {
	ctx := context.Background()

	start := time.Now().UTC().
		Add(48 * time.Hour).
		Truncate(time.Minute)

	end := start.Add(2 * time.Hour)

	partners := []DuoPartner{
		{UserID: 1, Role: "owner"},
		{UserID: 2, Role: "cleaner"},
	}

	evaluate := func(
		fixture *duoEffectiveFixture,
	) (DuoEffectiveAvailability, error) {
		return EvaluateEffectiveDuoAvailability(
			ctx, partners, fixture, fixture,
			start, end,
		)
	}

	t.Run("01_both_partners_available", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		result, err := evaluate(f)

		if err != nil ||
			!result.JointlyAvailable ||
			!result.Match.Eligible ||
			result.AvailablePartners != 2 ||
			len(f.checked) != 2 ||
			len(f.conflictChecked) != 2 {
			t.Fatalf("Incorrect result: %+v %v", result, err)
		}
	})

	t.Run("02_one_partner_blocked", func(t *testing.T) {
		f := &duoEffectiveFixture{
			validationErrors: map[uint]error{
				2: availability.ErrAvailabilityConflict,
			},
		}

		result, err := evaluate(f)

		if err != nil ||
			result.JointlyAvailable ||
			result.AvailablePartners != 1 ||
			result.Match.Eligible {
			t.Fatalf("Blocked partner accepted: %+v %v", result, err)
		}
	})

	t.Run("03_booking_conflict", func(t *testing.T) {
		f := &duoEffectiveFixture{
			conflicts: map[uint]bool{2: true},
		}

		result, err := evaluate(f)

		if err != nil ||
			result.JointlyAvailable ||
			result.AvailablePartners != 1 {
			t.Fatalf("Conflict accepted: %+v %v", result, err)
		}
	})

	t.Run("04_buffer_enforcement", func(t *testing.T) {
		f := &duoEffectiveFixture{buffer: 30}

		result, err := evaluate(f)

		if err != nil ||
			!result.JointlyAvailable ||
			!f.conflictStart.Equal(
				start.Add(-30*time.Minute),
			) ||
			!f.conflictEnd.Equal(
				end.Add(30*time.Minute),
			) {
			t.Fatal("Incorrect booking buffer")
		}
	})

	t.Run("05_incomplete_partnership", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		result, err := EvaluateEffectiveDuoAvailability(
			ctx, partners[:1], f, f, start, end,
		)

		if err != nil ||
			result.PartnershipReady ||
			result.Match.Eligible ||
			len(f.checked) != 0 {
			t.Fatal("Incomplete partnership accepted")
		}
	})

	t.Run("06_booking_rule_rejections", func(t *testing.T) {
		for _, denied := range []error{
			availability.ErrOutsideAvailability,
			availability.ErrMinimumNotice,
			availability.ErrBookingHorizonExceeded,
			availability.ErrMinimumDuration,
			availability.ErrMaximumDuration,
			availability.ErrInvalidTimeRange,
		} {
			f := &duoEffectiveFixture{
				validationErrors: map[uint]error{
					1: denied,
				},
			}

			result, err := evaluate(f)

			if err != nil ||
				result.JointlyAvailable ||
				result.AvailablePartners != 1 {
				t.Fatalf("Rule not enforced: %v", denied)
			}
		}
	})

	t.Run("07_database_error_propagation", func(t *testing.T) {
		expected := errors.New("database unavailable")

		for _, f := range []*duoEffectiveFixture{
			{
				validationErrors: map[uint]error{
					1: expected,
				},
			},
			{
				bufferErrors: map[uint]error{
					1: expected,
				},
			},
			{
				conflictErrors: map[uint]error{
					1: expected,
				},
			},
		} {
			_, err := evaluate(f)

			if !errors.Is(err, expected) {
				t.Fatalf("Database error swallowed: %v", err)
			}
		}
	})

	t.Run("08_invalid_booking_period", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		_, err := EvaluateEffectiveDuoAvailability(
			ctx, partners, f, f, end, start,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatal("Invalid booking period accepted")
		}
	})

	t.Run("09_invalid_partner_identity", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		_, err := EvaluateEffectiveDuoAvailability(
			ctx,
			[]DuoPartner{
				{UserID: 1},
				{UserID: 1},
			},
			f, f, start, end,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatal("Duplicate partner accepted")
		}
	})

	t.Run("10_invalid_buffer_and_dependencies", func(t *testing.T) {
		f := &duoEffectiveFixture{buffer: -1}

		_, err := evaluate(f)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatal("Invalid buffer accepted")
		}

		_, err = EvaluateEffectiveDuoAvailability(
			ctx, partners, nil, nil, start, end,
		)

		if err == nil {
			t.Fatal("Missing dependencies accepted")
		}
	})
}
