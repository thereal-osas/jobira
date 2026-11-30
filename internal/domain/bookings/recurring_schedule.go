package bookings

import (
	"errors"
	"strings"
	"time"
)

var (
	ErrInvalidRecurringSchedule = errors.New("invalid recurring booking schedule")
	ErrRecurringScheduleTooLong = errors.New("recurring booking schedule exceeds allowed limits")
)

const maxRecurringOccurrences = 52

type RecurringScheduleSlot struct {
	StartAt time.Time
	EndAt   time.Time
}

func GenerateRecurringSchedule(
	req CreateRecurringBookingRequest,
) ([]RecurringScheduleSlot, error) {
	frequency := strings.ToLower(strings.TrimSpace(req.Frequency))

	intervalDays := 0

	switch frequency {
	case "weekly":
		intervalDays = 7
	case "fortnightly":
		intervalDays = 14
	default:
		return nil, ErrInvalidRecurringSchedule
	}

	if req.DurationMinutes < 30 || req.DurationMinutes > 480 {
		return nil, ErrInvalidRecurringSchedule
	}

	timezone := strings.TrimSpace(req.Timezone)
	if timezone == "" {
		return nil, ErrInvalidRecurringSchedule
	}

	location, err := time.LoadLocation(timezone)
	if err != nil {
		return nil, ErrInvalidRecurringSchedule
	}

	startDate, err := time.Parse("2006-01-02", req.StartsOn)
	if err != nil {
		return nil, ErrInvalidRecurringSchedule
	}

	endDate, err := time.Parse("2006-01-02", req.EndsOn)
	if err != nil || endDate.Before(startDate) {
		return nil, ErrInvalidRecurringSchedule
	}

	clock, err := time.Parse("15:04", req.LocalStartTime)
	if err != nil {
		return nil, ErrInvalidRecurringSchedule
	}

	if startDate.Before(func() time.Time {
		now := time.Now().In(location)
		yesterday := now.AddDate(0, 0, -1)

		return time.Date(
			yesterday.Year(),
			yesterday.Month(),
			yesterday.Day(),
			0, 0, 0, 0,
			location,
		)
	}()) {
		return nil, ErrInvalidRecurringSchedule
	}

	slots := make([]RecurringScheduleSlot, 0)

	for date := startDate; !date.After(endDate); date = date.AddDate(0, 0, intervalDays) {
		if len(slots) >= maxRecurringOccurrences {
			return nil, ErrRecurringScheduleTooLong
		}

		localStart := time.Date(
			date.Year(),
			date.Month(),
			date.Day(),
			clock.Hour(),
			clock.Minute(),
			0,
			0,
			location,
		)

		if localStart.Year() != date.Year() ||
			localStart.Month() != date.Month() ||
			localStart.Day() != date.Day() ||
			localStart.Hour() != clock.Hour() ||
			localStart.Minute() != clock.Minute() {
			return nil, ErrInvalidRecurringSchedule
		}

		if isAmbiguousRecurringLocalTime(localStart, location) {
			return nil, ErrInvalidRecurringSchedule
		}

		if !localStart.After(time.Now()) {
			return nil, ErrInvalidRecurringSchedule
		}

		slots = append(slots, RecurringScheduleSlot{
			StartAt: localStart.UTC(),
			EndAt:   localStart.Add(time.Duration(req.DurationMinutes) * time.Minute).UTC(),
		})
	}

	if len(slots) == 0 {
		return nil, ErrInvalidRecurringSchedule
	}

	return slots, nil
}

func isAmbiguousRecurringLocalTime(
	localStart time.Time,
	location *time.Location,
) bool {
	year, month, day := localStart.Date()
	hour, minute, _ := localStart.Clock()

	for _, delta := range []time.Duration{
		-2 * time.Hour,
		-1 * time.Hour,
		time.Hour,
		2 * time.Hour,
	} {
		candidate := localStart.Add(delta).In(location)

		candidateYear, candidateMonth, candidateDay := candidate.Date()

		if candidateYear == year &&
			candidateMonth == month &&
			candidateDay == day &&
			candidate.Hour() == hour &&
			candidate.Minute() == minute &&
			!candidate.Equal(localStart) {
			return true
		}
	}

	return false
}
