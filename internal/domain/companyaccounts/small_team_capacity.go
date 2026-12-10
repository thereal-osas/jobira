package companyaccounts

import (
	"context"
	"errors"
	"time"
)

type SmallTeamMemberAvailability struct {
	UserID    uint   `json:"user_id"`
	Available bool   `json:"available"`
	Reason    string `json:"reason"`
}

type SmallTeamCapacity struct {
	ActiveMembers      int                           `json:"active_members"`
	AvailableMembers   int                           `json:"available_members"`
	UnavailableMembers int                           `json:"unavailable_members"`
	RequiredMembers    int                           `json:"required_members"`
	CapacityShortfall  int                           `json:"capacity_shortfall"`
	SufficientCapacity bool                          `json:"sufficient_capacity"`
	StartAt            time.Time                     `json:"start_at"`
	EndAt              time.Time                     `json:"end_at"`
	Members            []SmallTeamMemberAvailability `json:"members"`
}

func EvaluateSmallTeamCapacity(
	ctx context.Context,
	members []SmallTeamMember,
	validator DuoBookingSlotValidator,
	conflicts DuoBookingConflictChecker,
	start, end time.Time,
	required int,
) (SmallTeamCapacity, error) {
	result := SmallTeamCapacity{
		ActiveMembers:   len(members),
		RequiredMembers: required,
		StartAt:         start.UTC(),
		EndAt:           end.UTC(),
		Members:         make([]SmallTeamMemberAvailability, 0),
	}

	if required <= 0 ||
		start.IsZero() ||
		!end.After(start) ||
		!start.After(time.Now()) {
		return result, ErrInvalidInput
	}

	if validator == nil || conflicts == nil {
		return result, errors.New(
			"Small Team scheduling dependencies unavailable",
		)
	}

	seen := make(map[uint]bool)

	for _, member := range members {
		if member.UserID == 0 || seen[member.UserID] {
			return result, ErrInvalidInput
		}

		seen[member.UserID] = true
	}

	for _, member := range members {
		entry := SmallTeamMemberAvailability{
			UserID: member.UserID,
		}

		err := validator.ValidateBookingSlot(
			ctx, member.UserID, start, end,
		)

		if duoAvailabilityDenied(err) {
			entry.Reason = "outside_bookable_availability"
			result.UnavailableMembers++
			result.Members = append(result.Members, entry)
			continue
		}

		if err != nil {
			return result, err
		}

		bufferMinutes, err :=
			validator.BookingBufferMinutes(
				ctx, member.UserID,
			)

		if err != nil {
			return result, err
		}

		if bufferMinutes < 0 || bufferMinutes > 1440 {
			return result, ErrInvalidInput
		}

		buffer := time.Duration(bufferMinutes) * time.Minute

		conflict, err := conflicts.HasScheduleConflict(
			ctx,
			member.UserID,
			start.Add(-buffer),
			end.Add(buffer),
		)

		if err != nil {
			return result, err
		}

		if conflict {
			entry.Reason = "existing_booking_conflict"
			result.UnavailableMembers++
		} else {
			entry.Available = true
			entry.Reason = "available"
			result.AvailableMembers++
		}

		result.Members = append(result.Members, entry)
	}

	result.SufficientCapacity =
		result.AvailableMembers >= required

	if !result.SufficientCapacity {
		result.CapacityShortfall =
			required - result.AvailableMembers
	}

	return result, nil
}

func (r *SQLRepository) GetSmallTeamCapacity(
	ctx context.Context,
	companyID, requesterID uint,
	validator DuoBookingSlotValidator,
	conflicts DuoBookingConflictChecker,
	start, end time.Time,
	required int,
) (SmallTeamCapacity, error) {
	dashboard, err := r.GetSmallTeamPerformanceDashboard(
		ctx, companyID, requesterID,
	)

	if err != nil {
		return SmallTeamCapacity{}, err
	}

	return EvaluateSmallTeamCapacity(
		ctx,
		dashboard.Members,
		validator,
		conflicts,
		start,
		end,
		required,
	)
}
