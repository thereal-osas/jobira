package billing

import (
	"testing"
	"time"
)

func TestPlanRetirementDeadlineSecurity(t *testing.T) {
	now := time.Date(
		2026, 11, 30, 12, 0, 0, 0, time.UTC,
	)

	monthly := now.AddDate(0, 1, 0)
	annual := now.AddDate(1, 0, 0)
	earlier := now.AddDate(0, 0, 7)
	later := now.AddDate(0, 2, 0)
	expired := now.Add(-time.Second)
	zero := time.Time{}
	offset := monthly.In(
		time.FixedZone("offset", 5*60*60),
	)

	cases := []struct {
		name         string
		periodEnd    time.Time
		cancellation *time.Time
		clock        time.Time
		want         time.Time
		reject       bool
	}{
		{
			"monthly_paid_period",
			monthly, nil, now, monthly, false,
		},
		{
			"annual_paid_period",
			annual, nil, now, annual, false,
		},
		{
			"earlier_cancellation_preserved",
			monthly, &earlier, now, earlier, false,
		},
		{
			"later_cancellation_not_extended",
			monthly, &later, now, monthly, false,
		},
		{
			"matching_cancellation",
			monthly, &monthly, now, monthly, false,
		},
		{
			"missing_paid_period",
			zero, nil, now, zero, true,
		},
		{
			"expired_paid_period",
			expired, nil, now, zero, true,
		},
		{
			"elapsed_cancellation",
			monthly, &now, now, zero, true,
		},
		{
			"invalid_existing_cancellation",
			monthly, &zero, now, zero, true,
		},
		{
			"utc_normalisation",
			offset, nil, now, monthly, false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := planRetirementDeadline(
				tc.periodEnd,
				tc.cancellation,
				tc.clock,
			)

			if tc.reject {
				if err == nil || !got.IsZero() {
					t.Fatal("unsafe deadline accepted")
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if !got.Equal(tc.want) {
				t.Fatalf(
					"expected %v, got %v",
					tc.want, got,
				)
			}

			if got.Location() != time.UTC {
				t.Fatal("deadline not normalised to UTC")
			}

			if got.After(tc.periodEnd) {
				t.Fatal("paid period was extended")
			}

			if tc.cancellation != nil &&
				got.After(*tc.cancellation) {
				t.Fatal("existing cancellation was extended")
			}
		})
	}
}
