package companyaccounts

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/availability"
)

func TestSmallTeamCapacityAcceptance(t *testing.T) {
	ctx := context.Background()

	start := time.Now().UTC().
		Add(48 * time.Hour).
		Truncate(time.Minute)

	end := start.Add(2 * time.Hour)

	members := []SmallTeamMember{
		{UserID: 1, Role: "owner"},
		{UserID: 2, Role: "cleaner"},
		{UserID: 3, Role: "cleaner"},
	}

	evaluate := func(
		fixture *duoEffectiveFixture,
		required int,
	) (SmallTeamCapacity, error) {
		return EvaluateSmallTeamCapacity(
			ctx, members, fixture, fixture,
			start, end, required,
		)
	}

	t.Run("01_full_workforce_available", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		result, err := evaluate(f, 3)

		if err != nil ||
			!result.SufficientCapacity ||
			result.AvailableMembers != 3 ||
			result.UnavailableMembers != 0 ||
			result.CapacityShortfall != 0 ||
			len(result.Members) != 3 {
			t.Fatalf("Incorrect capacity: %+v %v", result, err)
		}
	})

	t.Run("02_partial_workforce_available", func(t *testing.T) {
		f := &duoEffectiveFixture{
			validationErrors: map[uint]error{
				3: availability.ErrAvailabilityConflict,
			},
		}

		result, err := evaluate(f, 2)

		if err != nil ||
			!result.SufficientCapacity ||
			result.AvailableMembers != 2 ||
			result.UnavailableMembers != 1 {
			t.Fatalf("Incorrect partial capacity: %+v %v", result, err)
		}
	})

	t.Run("03_capacity_shortfall", func(t *testing.T) {
		f := &duoEffectiveFixture{
			conflicts: map[uint]bool{
				2: true,
				3: true,
			},
		}

		result, err := evaluate(f, 3)

		if err != nil ||
			result.SufficientCapacity ||
			result.AvailableMembers != 1 ||
			result.CapacityShortfall != 2 {
			t.Fatalf("Incorrect shortfall: %+v %v", result, err)
		}
	})

	t.Run("04_individual_booking_conflicts", func(t *testing.T) {
		f := &duoEffectiveFixture{
			conflicts: map[uint]bool{2: true},
		}

		result, err := evaluate(f, 2)

		if err != nil ||
			!result.SufficientCapacity ||
			result.Members[1].Available ||
			result.Members[1].Reason != "existing_booking_conflict" ||
			!result.Members[0].Available ||
			!result.Members[2].Available {
			t.Fatalf("Incorrect conflict attribution: %+v %v", result, err)
		}
	})

	t.Run("05_booking_buffer_enforcement", func(t *testing.T) {
		f := &duoEffectiveFixture{buffer: 30}

		result, err := evaluate(f, 3)

		if err != nil ||
			!result.SufficientCapacity ||
			len(f.conflictChecked) != 3 ||
			!f.conflictStart.Equal(start.Add(-30*time.Minute)) ||
			!f.conflictEnd.Equal(end.Add(30*time.Minute)) {
			t.Fatal("Incorrect buffer enforcement")
		}
	})

	t.Run("06_booking_restrictions", func(t *testing.T) {
		for _, denied := range []error{
			availability.ErrOutsideAvailability,
			availability.ErrMinimumNotice,
			availability.ErrBookingHorizonExceeded,
			availability.ErrMinimumDuration,
			availability.ErrMaximumDuration,
		} {
			f := &duoEffectiveFixture{
				validationErrors: map[uint]error{
					1: denied,
				},
			}

			result, err := evaluate(f, 3)

			if err != nil ||
				result.SufficientCapacity ||
				result.AvailableMembers != 2 ||
				result.CapacityShortfall != 1 {
				t.Fatalf("Booking restriction ignored: %v", denied)
			}
		}
	})

	t.Run("07_empty_workforce", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		result, err := EvaluateSmallTeamCapacity(
			ctx, nil, f, f, start, end, 2,
		)

		if err != nil ||
			result.SufficientCapacity ||
			result.AvailableMembers != 0 ||
			result.CapacityShortfall != 2 ||
			len(f.checked) != 0 {
			t.Fatalf("Incorrect empty workforce: %+v %v", result, err)
		}
	})

	t.Run("08_invalid_member_identity", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		for _, invalid := range [][]SmallTeamMember{
			{{UserID: 0}},
			{{UserID: 1}, {UserID: 1}},
		} {
			_, err := EvaluateSmallTeamCapacity(
				ctx, invalid, f, f, start, end, 1,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("Invalid identity accepted: %v", err)
			}
		}
	})

	t.Run("09_invalid_capacity_and_period", func(t *testing.T) {
		f := &duoEffectiveFixture{}

		for _, required := range []int{0, -1} {
			_, err := evaluate(f, required)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatal("Invalid required capacity accepted")
			}
		}

		_, err := EvaluateSmallTeamCapacity(
			ctx, members, f, f, end, start, 2,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatal("Invalid booking period accepted")
		}

		result, err := evaluate(f, 5)

		if err != nil ||
			result.SufficientCapacity ||
			result.CapacityShortfall != 2 {
			t.Fatal("Demand exceeding workforce incorrectly handled")
		}
	})

	t.Run("10_dependency_failure_propagation", func(t *testing.T) {
		expected := errors.New("database unavailable")

		for _, f := range []*duoEffectiveFixture{
			{
				validationErrors: map[uint]error{1: expected},
			},
			{
				bufferErrors: map[uint]error{1: expected},
			},
			{
				conflictErrors: map[uint]error{1: expected},
			},
		} {
			_, err := evaluate(f, 2)

			if !errors.Is(err, expected) {
				t.Fatalf("Dependency failure swallowed: %v", err)
			}
		}

		_, err := EvaluateSmallTeamCapacity(
			ctx, members, nil, nil, start, end, 2,
		)

		if err == nil {
			t.Fatal("Missing dependencies accepted")
		}

		_, err = evaluate(
			&duoEffectiveFixture{buffer: -1}, 2,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatal("Invalid buffer accepted")
		}
	})
}
