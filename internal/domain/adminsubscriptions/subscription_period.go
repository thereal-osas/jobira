package adminsubscriptions

import "time"

// nextSubscriptionPeriodEnd calculates a calendar-aligned expiry.
// At month end, the day is capped to the final day of the target month.
func nextSubscriptionPeriodEnd(start time.Time, interval string) (time.Time, error) {
	years, months := 0, 0

	switch interval {
	case "monthly":
		months = 1
	case "annual":
		years = 1
	default:
		return time.Time{}, ErrInvalidInput
	}

	targetFirst := time.Date(
		start.Year()+years,
		start.Month()+time.Month(months),
		1,
		start.Hour(),
		start.Minute(),
		start.Second(),
		start.Nanosecond(),
		start.Location(),
	)

	lastDay := targetFirst.AddDate(0, 1, -1).Day()
	day := start.Day()

	if day > lastDay {
		day = lastDay
	}

	return targetFirst.AddDate(0, 0, day-1), nil
}

// selectSubscriptionPeriod preserves a valid active period for
// an unchanged plan. Otherwise, activation begins a new period.
func selectSubscriptionPeriod(
	now time.Time,
	interval string,
	existingPlanID uint,
	requestedPlanID uint,
	existingStatus string,
	existingStart time.Time,
	existingEnd time.Time,
) (time.Time, time.Time, error) {
	if existingStatus == "active" &&
		existingPlanID == requestedPlanID &&
		!existingStart.IsZero() &&
		existingEnd.After(now) {
		return existingStart, existingEnd, nil
	}

	end, err := nextSubscriptionPeriodEnd(now, interval)
	if err != nil {
		return time.Time{}, time.Time{}, err
	}

	return now, end, nil
}
