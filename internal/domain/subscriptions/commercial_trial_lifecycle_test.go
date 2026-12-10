package subscriptions

import (
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func TestCommercialSubscriptionTrialLifecycle(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		12, 0, 0, 0, time.UTC,
	)

	day := 24 * time.Hour

	end := start.Add(10 * day)
	legacyEnd := start.Add(14 * day)
	shortEnd := start.Add(5 * day)
	invalidEnd := start.Add(-day)
	zero := time.Time{}

	cases := []struct {
		name     string
		started  time.Time
		ends     *time.Time
		now      time.Time
		expected bool
	}{
		{"exact_start", start, &end, start, true},
		{"day_one", start, &end, start.Add(day), true},
		{"day_nine", start, &end, start.Add(9 * day), true},
		{"last_valid_instant", start, &end, end.Add(-time.Nanosecond), true},
		{"exact_ten_day_expiry", start, &end, end, false},
		{"after_expiry", start, &end, end.Add(time.Second), false},
		{"legacy_fourteen_day_valid_before_cap", start, &legacyEnd, start.Add(9 * day), true},
		{"legacy_fourteen_day_rejected_at_cap", start, &legacyEnd, end, false},
		{"legacy_fourteen_day_rejected_day_eleven", start, &legacyEnd, start.Add(11 * day), false},
		{"shorter_trial_preserved", start, &shortEnd, start.Add(4 * day), true},
		{"shorter_trial_exact_expiry", start, &shortEnd, shortEnd, false},
		{"future_trial_rejected", start, &end, start.Add(-time.Second), false},
		{"missing_start_rejected", zero, &end, start, false},
		{"missing_end_rejected", start, nil, start, false},
		{"invalid_end_rejected", start, &invalidEnd, start, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := commercialSubscriptionTrialActive(
				tc.started,
				tc.ends,
				tc.now,
			)

			if got != tc.expected {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected,
					got,
				)
			}
		})
	}
}

func TestCommercialLaunchDiscountBoundaries(t *testing.T) {
	start := time.Date(
		2027, time.March, 1,
		0, 0, 0, 0, time.UTC,
	)

	cases := []struct {
		name     string
		enabled  bool
		now      time.Time
		expected int
	}{
		{
			"before_launch_no_discount",
			true,
			start.Add(-time.Second),
			0,
		},
		{
			"free_standard_no_paid_discount",
			true,
			start.AddDate(0, 1, 0),
			0,
		},
		{
			"month_three_twenty_percent",
			true,
			start.AddDate(0, 2, 0),
			20,
		},
		{
			"month_four_twenty_percent",
			true,
			start.AddDate(0, 4, 0).Add(-time.Nanosecond),
			20,
		},
		{
			"month_five_normal_pricing",
			true,
			start.AddDate(0, 4, 0),
			0,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			phase := commercialpolicy.ResolvePromotionalPhase(
				tc.enabled,
				start,
				tc.now,
			)

			got := commercialpolicy.LaunchDiscountPercentage(
				phase,
			)

			if got != tc.expected {
				t.Fatalf(
					"expected discount %d, got %d",
					tc.expected,
					got,
				)
			}
		})
	}
}
