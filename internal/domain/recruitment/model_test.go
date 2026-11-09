package recruitment

import (
	"errors"
	"testing"
	"time"
)

func validOutcome() HiringOutcome {
	return HiringOutcome{
		ApplicationID:   10,
		JobID:           20,
		HiringCompanyID: 30,
		CandidateID:     40,
		EmploymentType:  EmploymentFullTime,
		Status:          StatusPending,
	}
}

func TestHiringOutcomeValidation(t *testing.T) {
	tests := []struct {
		name    string
		modify  func(*HiringOutcome)
		wantErr bool
	}{
		{
			name: "valid pending outcome",
		},
		{
			name: "missing application",
			modify: func(o *HiringOutcome) {
				o.ApplicationID = 0
			},
			wantErr: true,
		},
		{
			name: "missing hiring company",
			modify: func(o *HiringOutcome) {
				o.HiringCompanyID = 0
			},
			wantErr: true,
		},
		{
			name: "shift is not recruitment",
			modify: func(o *HiringOutcome) {
				o.EmploymentType = "shift"
			},
			wantErr: true,
		},
		{
			name: "confirmed without authorisation",
			modify: func(o *HiringOutcome) {
				o.Status = StatusConfirmed
			},
			wantErr: true,
		},
		{
			name: "valid confirmed hire",
			modify: func(o *HiringOutcome) {
				userID := uint(50)
				now := time.Now()

				o.Status = StatusConfirmed
				o.ConfirmedBy = &userID
				o.ConfirmedAt = &now
			},
		},
		{
			name: "cancelled cannot retain confirmation",
			modify: func(o *HiringOutcome) {
				userID := uint(50)
				now := time.Now()

				o.Status = StatusCancelled
				o.ConfirmedBy = &userID
				o.ConfirmedAt = &now
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			outcome := validOutcome()

			if tt.modify != nil {
				tt.modify(&outcome)
			}

			err := outcome.Validate()

			if tt.wantErr {
				if !errors.Is(err, ErrInvalidOutcome) {
					t.Fatalf(
						"expected invalid outcome, got %v",
						err,
					)
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
		})
	}
}

func TestHiringXPRequiresConfirmation(t *testing.T) {
	outcome := validOutcome()

	if outcome.EligibleForHiringXP() {
		t.Fatal("pending outcome must not earn XP")
	}

	userID := uint(50)
	now := time.Now()

	outcome.Status = StatusConfirmed
	outcome.ConfirmedBy = &userID
	outcome.ConfirmedAt = &now

	if !outcome.EligibleForHiringXP() {
		t.Fatal("confirmed outcome should be eligible")
	}
}

func TestEligibleEmploymentType(t *testing.T) {
	tests := []struct {
		value string
		want  bool
	}{
		{"full_time", true},
		{"part_time", true},
		{"ongoing", true},
		{" FULL_TIME ", true},
		{"shift", false},
		{"contract", false},
		{"", false},
	}

	for _, tt := range tests {
		if got := IsEligibleEmploymentType(tt.value); got != tt.want {
			t.Errorf(
				"employment type %q: got %v, want %v",
				tt.value,
				got,
				tt.want,
			)
		}
	}
}
