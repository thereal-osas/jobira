package billing

import (
	"errors"
	"time"
)

var errUnsafePlanRetirementDeadline = errors.New(
	"unsafe plan retirement deadline",
)

// planRetirementDeadline preserves the existing paid period
// without extending an earlier scheduled cancellation.
func planRetirementDeadline(
	periodEnd time.Time,
	existingCancellation *time.Time,
	now time.Time,
) (time.Time, error) {
	if periodEnd.IsZero() || now.IsZero() {
		return time.Time{}, errUnsafePlanRetirementDeadline
	}

	deadline := periodEnd.UTC()

	if existingCancellation != nil {
		if existingCancellation.IsZero() {
			return time.Time{}, errUnsafePlanRetirementDeadline
		}

		existing := existingCancellation.UTC()

		if existing.Before(deadline) {
			deadline = existing
		}
	}

	if !deadline.After(now.UTC()) {
		return time.Time{}, errUnsafePlanRetirementDeadline
	}

	return deadline, nil
}
