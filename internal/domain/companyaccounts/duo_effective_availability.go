package companyaccounts

import (
	"context"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/availability"
)

type DuoBookingSlotValidator interface {
	ValidateBookingSlot(
		context.Context, uint, time.Time, time.Time,
	) error

	BookingBufferMinutes(
		context.Context, uint,
	) (int, error)
}

type DuoBookingConflictChecker interface {
	HasScheduleConflict(
		context.Context, uint, time.Time, time.Time,
	) (bool, error)
}

type DuoEffectiveAvailability struct {
	PartnershipReady  bool           `json:"partnership_ready"`
	JointlyAvailable  bool           `json:"jointly_available"`
	AvailablePartners int            `json:"available_partners"`
	RequiredPartners  int            `json:"required_partners"`
	StartAt           time.Time      `json:"start_at"`
	EndAt             time.Time      `json:"end_at"`
	Match             DuoMatchResult `json:"match"`
}

func duoAvailabilityDenied(err error) bool {
	return errors.Is(err, availability.ErrAvailabilityConflict) ||
		errors.Is(err, availability.ErrOutsideAvailability) ||
		errors.Is(err, availability.ErrMinimumNotice) ||
		errors.Is(err, availability.ErrBookingHorizonExceeded) ||
		errors.Is(err, availability.ErrMinimumDuration) ||
		errors.Is(err, availability.ErrMaximumDuration) ||
		errors.Is(err, availability.ErrInvalidTimeRange)
}

func EvaluateEffectiveDuoAvailability(
	ctx context.Context,
	partners []DuoPartner,
	validator DuoBookingSlotValidator,
	conflicts DuoBookingConflictChecker,
	start, end time.Time,
) (DuoEffectiveAvailability, error) {
	result := DuoEffectiveAvailability{
		RequiredPartners: 2,
		StartAt:          start.UTC(),
		EndAt:            end.UTC(),
	}

	if start.IsZero() ||
		!end.After(start) ||
		!start.After(time.Now()) {
		return result, ErrInvalidInput
	}

	if validator == nil || conflicts == nil {
		return result, errors.New(
			"Duo scheduling dependencies unavailable",
		)
	}

	result.PartnershipReady =
		duoPartnershipReady(len(partners))

	if !result.PartnershipReady {
		result.Match.Reason = "partnership_incomplete"
		return result, nil
	}

	if partners[0].UserID == 0 ||
		partners[1].UserID == 0 ||
		partners[0].UserID == partners[1].UserID {
		return result, ErrInvalidInput
	}

	for _, partner := range partners {
		err := validator.ValidateBookingSlot(
			ctx, partner.UserID, start, end,
		)

		if duoAvailabilityDenied(err) {
			continue
		}

		if err != nil {
			return result, err
		}

		bufferMinutes, err :=
			validator.BookingBufferMinutes(
				ctx, partner.UserID,
			)

		if err != nil {
			return result, err
		}

		if bufferMinutes < 0 || bufferMinutes > 1440 {
			return result, ErrInvalidInput
		}

		buffer := time.Duration(bufferMinutes) *
			time.Minute

		conflict, err := conflicts.HasScheduleConflict(
			ctx,
			partner.UserID,
			start.Add(-buffer),
			end.Add(buffer),
		)

		if err != nil {
			return result, err
		}

		if conflict {
			continue
		}

		result.AvailablePartners++
	}

	result.JointlyAvailable =
		result.AvailablePartners == 2

	if result.JointlyAvailable {
		result.Match = DuoMatchResult{
			Eligible:          true,
			AvailabilityScore: 100,
			Reason:            "jointly_available",
		}
	} else {
		result.Match.Reason =
			"joint_availability_required"
	}

	return result, nil
}

func (r *SQLRepository) GetEffectiveDuoAvailability(
	ctx context.Context,
	companyID, requesterID uint,
	validator DuoBookingSlotValidator,
	conflicts DuoBookingConflictChecker,
	start, end time.Time,
) (DuoEffectiveAvailability, error) {
	dashboard, err := r.GetDuoPartnershipDashboard(
		ctx, companyID, requesterID,
	)

	if err != nil {
		return DuoEffectiveAvailability{}, err
	}

	return EvaluateEffectiveDuoAvailability(
		ctx,
		dashboard.Partners,
		validator,
		conflicts,
		start,
		end,
	)
}
