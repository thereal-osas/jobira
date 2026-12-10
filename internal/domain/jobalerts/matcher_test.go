package jobalerts

import (
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestMatchesJob(t *testing.T) {
	baseAlert := JobAlert{
		UserID:        10,
		Location:      "London",
		JobType:       "domestic",
		MinimumBudget: 50,
		IsActive:      true,
	}

	baseJob := jobs.Job{
		ID:       20,
		ClientID: 30,
		Location: "East London",
		JobType:  "domestic",
		Budget:   75,
		Status:   jobs.StatusOpen,
	}

	tests := []struct {
		name   string
		change func(*JobAlert, *jobs.Job)
		want   bool
	}{
		{
			name: "matching active alert",
			want: true,
		},
		{
			name: "inactive alert",
			change: func(a *JobAlert, _ *jobs.Job) {
				a.IsActive = false
			},
		},
		{
			name: "pending payment job",
			change: func(_ *JobAlert, j *jobs.Job) {
				j.Status = jobs.StatusPendingPayment
			},
		},
		{
			name: "paused job",
			change: func(_ *JobAlert, j *jobs.Job) {
				j.Status = jobs.StatusPaused
			},
		},
		{
			name: "own job",
			change: func(a *JobAlert, j *jobs.Job) {
				a.UserID = j.ClientID
			},
		},
		{
			name: "different job type",
			change: func(_ *JobAlert, j *jobs.Job) {
				j.JobType = "commercial"
			},
		},
		{
			name: "different location",
			change: func(_ *JobAlert, j *jobs.Job) {
				j.Location = "Manchester"
			},
		},
		{
			name: "below minimum budget",
			change: func(_ *JobAlert, j *jobs.Job) {
				j.Budget = 30
			},
		},
		{
			name: "unspecified budget",
			change: func(_ *JobAlert, j *jobs.Job) {
				j.Budget = 0
			},
			want: true,
		},
		{
			name: "case insensitive matching",
			change: func(a *JobAlert, j *jobs.Job) {
				a.JobType = " DOMESTIC "
				j.Location = "EAST LONDON"
			},
			want: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			alert := baseAlert
			job := baseJob

			if tt.change != nil {
				tt.change(&alert, &job)
			}

			got := MatchesJob(alert, job)

			if got != tt.want {
				t.Fatalf(
					"MatchesJob() = %v, want %v",
					got,
					tt.want,
				)
			}
		})
	}
}
