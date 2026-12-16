package jobs_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestLiveModerationMutationSecurity(t *testing.T) {
	cases := []struct {
		name           string
		target         string
		actorStatus    string
		suspendedOwner bool
		change         func(*jobs.Job)
		expected       error
	}{
		{
			name:   "administrator_pause",
			target: "paused",
		},
		{
			name:   "administrator_close",
			target: "closed",
		},
		{
			name:           "moderate_suspended_owner",
			target:         "paused",
			suspendedOwner: true,
		},
		{
			name:        "suspended_administrator_denied",
			target:      "paused",
			actorStatus: "suspended",
			expected:    jobs.ErrForbidden,
		},
		{
			name:   "right_to_work_smuggling_denied",
			target: "paused",
			change: func(j *jobs.Job) {
				j.RequiresRightToWork = !j.RequiresRightToWork
			},
			expected: jobs.ErrForbidden,
		},

		{
			name:   "title_smuggling_denied",
			target: "paused",
			change: func(j *jobs.Job) {
				j.Title = "Unauthorized title"
			},
			expected: jobs.ErrForbidden,
		},
		{
			name:   "description_smuggling_denied",
			target: "paused",
			change: func(j *jobs.Job) {
				j.Description = "Unauthorized description"
			},
			expected: jobs.ErrForbidden,
		},
		{
			name:   "budget_smuggling_denied",
			target: "closed",
			change: func(j *jobs.Job) {
				j.Budget = 999
			},
			expected: jobs.ErrForbidden,
		},
		{
			name:   "location_smuggling_denied",
			target: "paused",
			change: func(j *jobs.Job) {
				j.Location = "Unauthorized location"
			},
			expected: jobs.ErrForbidden,
		},
		{
			name:   "latitude_smuggling_denied",
			target: "paused",
			change: func(j *jobs.Job) {
				value := 51.5074
				j.Latitude = &value
			},
			expected: jobs.ErrForbidden,
		},
		{
			name:   "longitude_smuggling_denied",
			target: "closed",
			change: func(j *jobs.Job) {
				value := -0.1278
				j.Longitude = &value
			},
			expected: jobs.ErrForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := preparePostingFailure(t, 2, 1)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				30*time.Second,
			)
			defer cancel()

			repo := jobs.NewSQLRepository(db)

			job := &jobs.Job{
				ClientID:    7,
				Title:       "Original moderation fixture",
				Description: "Original description",
				Location:    "London",
				JobType:     "domestic",
				ListingType: "shift",
				JobPurpose:  "personal_cleaning",
				Budget:      50,
				Status:      "open",
			}

			if err := repo.Create(ctx, job); err != nil {
				t.Fatal(err)
			}

			original, err := repo.GetByID(ctx, job.ID)
			if err != nil {
				t.Fatal(err)
			}

			actorStatus := tc.actorStatus
			if actorStatus == "" {
				actorStatus = "active"
			}

			var adminID uint

			err = db.QueryRowContext(ctx, `
                INSERT INTO users (
                    full_name, email, password_hash,
                    role, account_status
                )
                VALUES (
                    'Moderation administrator',
                    'moderation-admin@example.invalid',
                    'fixture-hash',
                    'admin', $1
                )
                RETURNING id
            `, actorStatus).Scan(&adminID)

			if err != nil {
				t.Fatal(err)
			}

			if adminID == 7 {
				t.Fatal("administrator reused owner identity")
			}

			if tc.suspendedOwner {
				_, err := db.ExecContext(ctx, `
                    UPDATE users
                    SET account_status='suspended'
                    WHERE id=7
                `)
				if err != nil {
					t.Fatal(err)
				}
			}

			candidate := *original
			candidate.Status = tc.target

			if tc.change != nil {
				tc.change(&candidate)
			}

			assertPostingFailureCounters(t, db, 2, 1, 1)

			err = repo.UpdateProtectedAs(
				ctx,
				adminID,
				&candidate,
				original.Status,
				original.UpdatedAt,
				false,
			)

			if tc.expected != nil {
				if !errors.Is(err, tc.expected) {
					t.Fatalf(
						"expected %v, got %v",
						tc.expected, err,
					)
				}
			} else if err != nil {
				t.Fatalf(
					"authorized moderation failed: %v", err,
				)
			}

			persisted, err := repo.GetByID(ctx, job.ID)
			if err != nil {
				t.Fatal(err)
			}

			expected := *original

			if tc.expected == nil {
				expected.Status = tc.target

				if !persisted.UpdatedAt.After(
					original.UpdatedAt,
				) {
					t.Fatal("version did not advance")
				}

				expected.UpdatedAt = persisted.UpdatedAt
			} else if !candidate.UpdatedAt.Equal(
				original.UpdatedAt,
			) {
				t.Fatal("rejected candidate version changed")
			}

			if !reflect.DeepEqual(&expected, persisted) {
				t.Fatalf(
					"unexpected persisted mutation: expected=%+v actual=%+v",
					expected, *persisted,
				)
			}

			assertPostingFailureCounters(t, db, 2, 1, 1)
		})
	}
}
