package adminsubscriptions

import (
	"errors"
	"testing"
	"time"
)

func TestNextSubscriptionPeriodEnd(t *testing.T) {
	cases := []struct {
		name     string
		start    time.Time
		interval string
		expected time.Time
	}{
		{
			"normal month",
			time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC),
			"monthly",
			time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC),
		},
		{
			"January month end",
			time.Date(2027, 1, 31, 12, 0, 0, 0, time.UTC),
			"monthly",
			time.Date(2027, 2, 28, 12, 0, 0, 0, time.UTC),
		},
		{
			"leap year February",
			time.Date(2028, 1, 31, 12, 0, 0, 0, time.UTC),
			"monthly",
			time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC),
		},
		{
			"annual leap day",
			time.Date(2028, 2, 29, 12, 0, 0, 0, time.UTC),
			"annual",
			time.Date(2029, 2, 28, 12, 0, 0, 0, time.UTC),
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			actual, err := nextSubscriptionPeriodEnd(tc.start, tc.interval)
			if err != nil {
				t.Fatal(err)
			}
			if !actual.Equal(tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, actual)
			}
		})
	}

	if _, err := nextSubscriptionPeriodEnd(time.Now(), "weekly"); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected invalid interval error, got %v", err)
	}
}

func TestSelectSubscriptionPeriod(t *testing.T) {
	now := time.Date(2026, 11, 21, 12, 0, 0, 0, time.UTC)
	previousStart := now.AddDate(0, 0, -10)
	futureEnd := now.AddDate(0, 0, 20)
	expiredEnd := now.Add(-time.Hour)

	cases := []struct {
		name           string
		existingPlanID uint
		requestedID    uint
		status         string
		end            time.Time
		preserve       bool
	}{
		{"same active plan", 2, 2, "active", futureEnd, true},
		{"expired plan", 2, 2, "active", expiredEnd, false},
		{"different plan", 2, 3, "active", futureEnd, false},
		{"cancelled plan", 2, 2, "cancelled", futureEnd, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			start, end, err := selectSubscriptionPeriod(
				now, "monthly",
				tc.existingPlanID, tc.requestedID,
				tc.status, previousStart, tc.end,
			)
			if err != nil {
				t.Fatal(err)
			}

			if tc.preserve {
				if !start.Equal(previousStart) || !end.Equal(futureEnd) {
					t.Fatal("existing active period was not preserved")
				}
			} else {
				expectedEnd, _ := nextSubscriptionPeriodEnd(now, "monthly")
				if !start.Equal(now) || !end.Equal(expectedEnd) {
					t.Fatal("expected a fresh subscription period")
				}
			}
		})
	}
}
