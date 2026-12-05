package jobs_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestLiveMutationRepositorySecurity(t *testing.T) {
	cases := []struct {
		name          string
		operation     string
		role          string
		family        string
		accountStatus string
		outsider      bool
		expected      error
	}{
		{
			"owner_pause", "pause",
			"client", "household", "active",
			false, nil,
		},
		{
			"owner_update", "update",
			"client", "household", "active",
			false, nil,
		},
		{
			"owner_delete", "delete",
			"client", "household", "active",
			false, nil,
		},
		{
			"owner_reopen", "reopen",
			"client", "household", "active",
			false, nil,
		},
		{
			"outsider_update_denied", "update",
			"client", "household", "active",
			true, jobs.ErrForbidden,
		},
		{
			"outsider_delete_denied", "delete",
			"client", "household", "active",
			true, jobs.ErrForbidden,
		},
		{
			"suspended_owner_update_denied", "update",
			"client", "household", "suspended",
			false, jobs.ErrForbidden,
		},
		{
			"suspended_owner_delete_denied", "delete",
			"client", "household", "suspended",
			false, jobs.ErrForbidden,
		},
		{
			"stale_version_denied", "stale",
			"client", "household", "active",
			false, jobs.ErrConcurrentJobUpdate,
		},
		{
			"forged_owner_denied", "forge_owner",
			"client", "household", "active",
			false, jobs.ErrForbidden,
		},
		{
			"changed_purpose_denied", "forge_purpose",
			"client", "household", "active",
			false, jobs.ErrForbidden,
		},
		{
			"changed_family_reopen_denied", "reopen",
			"cleaner", "solo", "active",
			false, jobs.ErrForbidden,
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
				Title:       "Original mutation fixture",
				Description: "Isolated live security test",
				Location:    "London",
				JobType:     "domestic",
				ListingType: "shift",
				JobPurpose:  "personal_cleaning",
				Budget:      50,
				Status:      "open",
			}

			if err := repo.Create(ctx, job); err != nil {
				t.Fatalf("fixture creation failed: %v", err)
			}

			if tc.operation == "reopen" {
				_, err := db.ExecContext(
					ctx,
					`UPDATE jobs SET status='paused' WHERE id=$1`,
					job.ID,
				)
				if err != nil {
					t.Fatal(err)
				}
			}

			_, err := db.ExecContext(
				ctx,
				`UPDATE users
                 SET role=$1,
                     account_family=$2,
                     account_status=$3
                 WHERE id=7`,
				tc.role,
				tc.family,
				tc.accountStatus,
			)
			if err != nil {
				t.Fatal(err)
			}

			actorID := uint(7)

			if tc.outsider {
				err := db.QueryRowContext(
					ctx,
					`INSERT INTO users (
                        full_name, email, password_hash,
                        role, account_family, account_status
                     )
                     VALUES (
                        'Mutation outsider',
                        'mutation-outsider@example.invalid',
                        'fixture-hash',
                        'client', 'household', 'active'
                     )
                     RETURNING id`,
				).Scan(&actorID)

				if err != nil {
					t.Fatal(err)
				}

				if actorID == 7 {
					t.Fatal("outsider fixture reused owner identity")
				}
			}

			var originalTitle string
			var originalStatus string
			var originalPurpose string
			var originalVersion time.Time

			err = db.QueryRowContext(
				ctx,
				`SELECT title, status, job_purpose, updated_at
                 FROM jobs WHERE id=$1`,
				job.ID,
			).Scan(
				&originalTitle,
				&originalStatus,
				&originalPurpose,
				&originalVersion,
			)
			if err != nil {
				t.Fatal(err)
			}

			job.Status = originalStatus
			job.UpdatedAt = originalVersion

			assertPostingFailureCounters(t, db, 2, 1, 1)

			expectedVersion := originalVersion

			switch tc.operation {
			case "pause":
				job.Status = "paused"

			case "update":
				job.Title = "Authorized updated title"

			case "reopen":
				job.Status = "open"

			case "stale":
				expectedVersion = originalVersion.Add(-time.Second)
				job.Title = "Rejected stale update"

			case "forge_owner":
				job.ClientID = 999

			case "forge_purpose":
				job.JobPurpose = "commercial_cleaning"
			}

			if tc.operation == "delete" {
				err = repo.DeleteAs(ctx, actorID, job.ID)
			} else {
				err = repo.UpdateProtectedAs(
					ctx,
					actorID,
					job,
					originalStatus,
					expectedVersion,
					tc.operation == "update" ||
						tc.operation == "reopen",
				)
			}

			if tc.expected != nil {
				if !errors.Is(err, tc.expected) {
					t.Fatalf(
						"expected %v, got %v",
						tc.expected, err,
					)
				}
			} else if err != nil {
				t.Fatalf("authorized mutation failed: %v", err)
			}

			if tc.operation == "delete" && tc.expected == nil {
				assertPostingFailureCounters(t, db, 2, 1, 0)
				return
			}

			var persistedOwner uint
			var persistedTitle string
			var persistedStatus string
			var persistedPurpose string
			var persistedVersion time.Time

			err = db.QueryRowContext(
				ctx,
				`SELECT client_id, title, status,
                        job_purpose, updated_at
                 FROM jobs WHERE id=$1`,
				job.ID,
			).Scan(
				&persistedOwner,
				&persistedTitle,
				&persistedStatus,
				&persistedPurpose,
				&persistedVersion,
			)
			if err != nil {
				t.Fatal(err)
			}

			if persistedOwner != 7 {
				t.Fatal("persisted ownership changed")
			}

			if persistedPurpose != originalPurpose {
				t.Fatal("persisted purpose changed")
			}

			if tc.expected != nil {
				if persistedTitle != originalTitle ||
					persistedStatus != originalStatus ||
					!persistedVersion.Equal(originalVersion) {
					t.Fatal("rejected mutation changed persisted state")
				}
			} else {
				if persistedTitle != job.Title ||
					persistedStatus != job.Status {
					t.Fatal("authorized mutation was not persisted")
				}

				if !persistedVersion.After(originalVersion) {
					t.Fatal("successful mutation did not advance version")
				}
			}

			assertPostingFailureCounters(t, db, 2, 1, 1)
		})
	}
}
