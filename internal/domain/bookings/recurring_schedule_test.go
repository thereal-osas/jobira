package bookings

import (
	"errors"
	"testing"
	"time"
)

func recurringTestRequest() CreateRecurringBookingRequest {
	return CreateRecurringBookingRequest{
		Frequency:       "weekly",
		Timezone:        "Europe/London",
		LocalStartTime:  "09:00",
		DurationMinutes: 120,
		StartsOn:        "2027-03-22",
		EndsOn:          "2027-04-05",
	}
}

func TestGenerateRecurringScheduleWeeklyDST(t *testing.T) {
	req := recurringTestRequest()

	slots, err := GenerateRecurringSchedule(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []string{
		"2027-03-22T09:00:00Z",
		"2027-03-29T08:00:00Z",
		"2027-04-05T08:00:00Z",
	}

	if len(slots) != len(expected) {
		t.Fatalf("expected %d slots, got %d", len(expected), len(slots))
	}

	for i, want := range expected {
		if got := slots[i].StartAt.Format(time.RFC3339); got != want {
			t.Errorf("slot %d: expected %s, got %s", i, want, got)
		}

		if duration := slots[i].EndAt.Sub(slots[i].StartAt); duration != 2*time.Hour {
			t.Errorf("slot %d: expected 2 hours, got %v", i, duration)
		}
	}
}

func TestGenerateRecurringScheduleFortnightly(t *testing.T) {
	req := recurringTestRequest()
	req.Frequency = "fortnightly"
	req.EndsOn = "2027-04-19"

	slots, err := GenerateRecurringSchedule(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []string{
		"2027-03-22T09:00:00Z",
		"2027-04-05T08:00:00Z",
		"2027-04-19T08:00:00Z",
	}

	if len(slots) != len(expected) {
		t.Fatalf("expected %d slots, got %d", len(expected), len(slots))
	}

	for i, want := range expected {
		if got := slots[i].StartAt.Format(time.RFC3339); got != want {
			t.Errorf("slot %d: expected %s, got %s", i, want, got)
		}
	}
}

func TestGenerateRecurringScheduleInvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		change func(*CreateRecurringBookingRequest)
	}{
		{
			name: "unsupported frequency",
			change: func(r *CreateRecurringBookingRequest) {
				r.Frequency = "daily"
			},
		},
		{
			name: "invalid timezone",
			change: func(r *CreateRecurringBookingRequest) {
				r.Timezone = "Invalid/Timezone"
			},
		},
		{
			name: "invalid duration",
			change: func(r *CreateRecurringBookingRequest) {
				r.DurationMinutes = 0
			},
		},
		{
			name: "invalid start date",
			change: func(r *CreateRecurringBookingRequest) {
				r.StartsOn = "not-a-date"
			},
		},
		{
			name: "end before start",
			change: func(r *CreateRecurringBookingRequest) {
				r.EndsOn = "2027-03-01"
			},
		},
		{
			name: "invalid clock",
			change: func(r *CreateRecurringBookingRequest) {
				r.LocalStartTime = "25:00"
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := recurringTestRequest()
			tt.change(&req)

			_, err := GenerateRecurringSchedule(req)

			if !errors.Is(err, ErrInvalidRecurringSchedule) {
				t.Fatalf("expected invalid schedule error, got %v", err)
			}
		})
	}
}

func TestGenerateRecurringScheduleTooManyOccurrences(t *testing.T) {
	req := recurringTestRequest()
	req.EndsOn = "2028-06-01"

	_, err := GenerateRecurringSchedule(req)

	if !errors.Is(err, ErrRecurringScheduleTooLong) {
		t.Fatalf("expected schedule too long error, got %v", err)
	}
}

func TestGenerateRecurringScheduleNonexistentDSTTime(t *testing.T) {
	req := recurringTestRequest()
	req.StartsOn = "2027-03-28"
	req.EndsOn = "2027-03-28"
	req.LocalStartTime = "01:30"

	_, err := GenerateRecurringSchedule(req)

	if !errors.Is(err, ErrInvalidRecurringSchedule) {
		t.Fatalf("expected invalid schedule error for nonexistent local time, got %v", err)
	}
}

func TestGenerateRecurringScheduleAutumnDST(t *testing.T) {
	req := recurringTestRequest()
	req.StartsOn = "2027-10-18"
	req.EndsOn = "2027-11-01"

	slots, err := GenerateRecurringSchedule(req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	expected := []string{
		"2027-10-18T08:00:00Z",
		"2027-10-25T08:00:00Z",
		"2027-11-01T09:00:00Z",
	}

	if len(slots) != len(expected) {
		t.Fatalf("expected %d slots, got %d", len(expected), len(slots))
	}

	for i, want := range expected {
		if got := slots[i].StartAt.Format(time.RFC3339); got != want {
			t.Errorf("slot %d: expected %s, got %s", i, want, got)
		}
	}
}

func TestGenerateRecurringScheduleAmbiguousAutumnTime(t *testing.T) {
	req := recurringTestRequest()
	req.StartsOn = "2027-10-31"
	req.EndsOn = "2027-10-31"
	req.LocalStartTime = "01:30"

	_, err := GenerateRecurringSchedule(req)

	if !errors.Is(err, ErrInvalidRecurringSchedule) {
		t.Fatalf(
			"expected ambiguous local time to be rejected, got %v",
			err,
		)
	}
}
