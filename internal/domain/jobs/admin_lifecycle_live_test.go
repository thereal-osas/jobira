package jobs_test

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestLiveAdministratorLifecycleSecurity(t *testing.T) {
	cases := []struct {
		name         string
		operation    string
		actorRole    string
		actorStatus  string
		suspendOwner bool
		forbid       bool
	}{
		{"administrator_reopen", "reopen", "admin", "active", false, false},
		{"administrator_delete", "delete", "admin", "active", false, false},
		{"suspended_administrator_reopen", "reopen", "admin", "suspended", false, true},
		{"suspended_administrator_delete", "delete", "admin", "suspended", false, true},
		{"suspended_owner_reopen", "reopen", "admin", "active", true, true},
		{"suspended_owner_delete", "delete", "admin", "active", true, false},
		{"outsider_reopen", "reopen", "client", "active", false, true},
		{"outsider_delete", "delete", "client", "active", false, true},
		{"missing_actor_reopen", "reopen", "", "", false, true},
		{"missing_actor_delete", "delete", "", "", false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db := preparePostingFailure(t, 2, 1)

			ctx, cancel := context.WithTimeout(
				context.Background(), 30*time.Second,
			)
			defer cancel()

			repo := jobs.NewSQLRepository(db)

			job := &jobs.Job{
				ClientID:    7,
				Title:       "Administrator lifecycle fixture",
				Description: "Isolated security test",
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

			if tc.operation == "reopen" {
				paused := *original
				paused.Status = "paused"

				if err := repo.UpdateProtectedAs(
					ctx, 7, &paused,
					original.Status,
					original.UpdatedAt,
					false,
				); err != nil {
					t.Fatal(err)
				}

				original, err = repo.GetByID(ctx, job.ID)
				if err != nil {
					t.Fatal(err)
				}
			}

			actorID := uint(999999)

			if tc.actorRole != "" {
				var family any

				if tc.actorRole == "client" {
					family = "household"
				}

				err = db.QueryRowContext(ctx, `
                    INSERT INTO users (
                        full_name, email, password_hash,
                        role, account_family, account_status
                    )
                    VALUES (
                        'Lifecycle actor',
                        'lifecycle@example.invalid',
                        'fixture-hash',
                        $1, $2, $3
                    )
                    RETURNING id
                `, tc.actorRole, family, tc.actorStatus).
					Scan(&actorID)

				if err != nil {
					t.Fatal(err)
				}
			}

			if actorID == 7 {
				t.Fatal("actor reused owner identity")
			}

			if tc.suspendOwner {
				if _, err := db.ExecContext(ctx, `
                    UPDATE users
                    SET account_status = 'suspended'
                    WHERE id = 7
                `); err != nil {
					t.Fatal(err)
				}
			}

			assertPostingFailureCounters(t, db, 2, 1, 1)

			candidate := *original

			switch tc.operation {
			case "reopen":
				candidate.Status = "open"

				err = repo.UpdateProtectedAs(
					ctx, actorID, &candidate,
					original.Status,
					original.UpdatedAt,
					true,
				)

			case "delete":
				err = repo.DeleteAs(ctx, actorID, job.ID)

			default:
				t.Fatal("unknown operation")
			}

			if tc.forbid {
				if !errors.Is(err, jobs.ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}

				persisted, readErr := repo.GetByID(ctx, job.ID)

				if readErr != nil {
					t.Fatal(readErr)
				}

				if !reflect.DeepEqual(original, persisted) {
					t.Fatal("rejected operation modified persisted job")
				}

				if !candidate.UpdatedAt.Equal(original.UpdatedAt) {
					t.Fatal("rejected operation changed candidate version")
				}

				assertPostingFailureCounters(t, db, 2, 1, 1)
				return
			}

			if err != nil {
				t.Fatalf("authorized operation failed: %v", err)
			}

			if tc.operation == "delete" {
				_, readErr := repo.GetByID(ctx, job.ID)

				if !errors.Is(readErr, jobs.ErrJobNotFound) {
					t.Fatalf("deleted job remains accessible: %v", readErr)
				}

				assertPostingFailureCounters(t, db, 2, 1, 0)
				return
			}

			persisted, readErr := repo.GetByID(ctx, job.ID)
			if readErr != nil {
				t.Fatal(readErr)
			}

			if !persisted.UpdatedAt.After(original.UpdatedAt) {
				t.Fatal("reopened job version did not advance")
			}

			expected := *original
			expected.Status = "open"
			expected.UpdatedAt = persisted.UpdatedAt

			if !reflect.DeepEqual(&expected, persisted) {
				t.Fatal("reopen modified protected job content")
			}

			assertPostingFailureCounters(t, db, 2, 1, 1)
		})
	}
}
