package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestLiveCreationRepositorySecurity(t *testing.T) {
	cases := []struct {
		name       string
		role       string
		family     string
		status     string
		purpose    string
		jobType    string
		allowed    bool
		countUsage bool
		direct     bool
	}{
		{"household_personal", "client", "household", "active", "personal_cleaning", "domestic", true, true, false},
		{"business_commercial", "client", "business_client", "active", "commercial_cleaning", "commercial", true, true, false},
		{"household_commercial_denied", "client", "household", "active", "commercial_cleaning", "commercial", false, true, false},
		{"solo_denied", "cleaner", "solo", "active", "personal_cleaning", "domestic", false, true, false},
		{"duo_denied", "cleaner", "duo", "active", "personal_cleaning", "domestic", false, true, false},
		{"small_team_denied", "cleaner", "small_team", "active", "personal_cleaning", "domestic", false, true, false},
		{"suspended_household_denied", "client", "household", "suspended", "personal_cleaning", "domestic", false, true, false},
		{"suspended_business_denied", "client", "business_client", "suspended", "commercial_cleaning", "commercial", false, true, false},
		{"direct_create_allowed", "client", "household", "active", "personal_cleaning", "domestic", true, false, true},
		{"direct_create_denied", "cleaner", "solo", "active", "personal_cleaning", "domestic", false, false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := preparePostingFailure(t, 2, 1)

			ctx, cancel := context.WithTimeout(
				context.Background(), 30*time.Second,
			)
			defer cancel()

			_, err := db.ExecContext(ctx, `
                UPDATE users
                SET role = $1,
                    account_family = $2,
                    account_status = $3
                WHERE id = 7
            `, tc.role, tc.family, tc.status)

			if err != nil {
				t.Fatal(err)
			}

			assertPostingFailureCounters(t, db, 2, 1, 0)

			job := &jobs.Job{
				ClientID:    7,
				Title:       "Live creation security fixture",
				Description: "Isolated repository security test",
				Location:    "London",
				JobType:     tc.jobType,
				ListingType: "shift",
				JobPurpose:  tc.purpose,
				Budget:      50,
				Status:      "open",
			}

			repo := jobs.NewSQLRepository(db)

			if tc.direct {
				err = repo.Create(ctx, job)
			} else {
				err = repo.CreateWithPostingUsage(
					ctx, job, tc.countUsage, tc.countUsage,
				)
			}

			if !tc.allowed {
				if !errors.Is(err, jobs.ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}

				assertPostingFailureCounters(t, db, 2, 1, 0)
				return
			}

			if err != nil {
				t.Fatalf("authorized creation failed: %v", err)
			}

			if job.ID == 0 {
				t.Fatal("missing persisted job ID")
			}

			var owner uint
			var purpose, status string

			err = db.QueryRowContext(ctx, `
                SELECT client_id, job_purpose, status
                FROM jobs
                WHERE id = $1
            `, job.ID).Scan(&owner, &purpose, &status)

			if err != nil {
				t.Fatal(err)
			}

			if owner != 7 || purpose != tc.purpose || status != "open" {
				t.Fatalf(
					"unexpected persisted job: owner=%d purpose=%s status=%s",
					owner, purpose, status,
				)
			}

			lifetime, daily := 2, 1

			if tc.countUsage {
				lifetime++
				daily++
			}

			assertPostingFailureCounters(
				t, db, lifetime, daily, 1,
			)
		})
	}
}
