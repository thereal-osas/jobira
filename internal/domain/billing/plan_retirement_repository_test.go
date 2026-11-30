package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestPlanRetirementRepositorySecurity(t *testing.T) {
	ctx := context.Background()
	deadline := time.Now().UTC().Add(time.Minute)
	dbFailure := errors.New("database failure")

	claim := PlanRetirementClaim{
		ID:          10,
		PlanID:      3,
		Attempts:    2,
		LockedUntil: deadline,
	}

	t.Run("atomic_enqueue", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectExec(
			`INSERT INTO subscription_plan_retirements[\s\S]*ON CONFLICT[\s\S]*DO NOTHING`,
		).WithArgs(uint(3)).
			WillReturnResult(sqlmock.NewResult(1, 1))

		mock.ExpectCommit()

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}

		if err := EnqueuePlanRetirement(ctx, tx, 3); err != nil {
			t.Fatal(err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid_enqueue", func(t *testing.T) {
		err := EnqueuePlanRetirement(ctx, nil, 0)
		if !errors.Is(err, ErrInvalidRetirementClaim) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("duplicate_enqueue", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectExec(
			`INSERT INTO subscription_plan_retirements[\s\S]*ON CONFLICT`,
		).WithArgs(uint(3)).
			WillReturnResult(sqlmock.NewResult(0, 0))

		mock.ExpectCommit()

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}

		if err := EnqueuePlanRetirement(ctx, tx, 3); err != nil {
			t.Fatal(err)
		}

		if err := tx.Commit(); err != nil {
			t.Fatal(err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("enqueue_database_failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectBegin()

		mock.ExpectExec(
			`INSERT INTO subscription_plan_retirements`,
		).WithArgs(uint(3)).
			WillReturnError(dbFailure)

		mock.ExpectRollback()

		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}

		err = EnqueuePlanRetirement(ctx, tx, 3)

		if !errors.Is(err, dbFailure) {
			t.Fatalf("unexpected error: %v", err)
		}

		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("atomic_worker_claim", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(
			`WITH candidate AS[\s\S]*FOR UPDATE SKIP LOCKED[\s\S]*RETURNING`,
		).WithArgs(int64(60)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"id", "plan_id", "attempts", "locked_until",
				}).AddRow(10, 3, 2, deadline),
			)

		repo := NewPlanRetirementRepository(db)

		got, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || got == nil ||
			got.ID != claim.ID ||
			got.PlanID != claim.PlanID ||
			got.Attempts != claim.Attempts ||
			!got.LockedUntil.Equal(deadline) {
			t.Fatalf("unexpected claim: %+v, %v", got, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("empty_queue", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(
			`WITH candidate AS`,
		).WithArgs(int64(60)).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"id", "plan_id", "attempts", "locked_until",
				}),
			)

		repo := NewPlanRetirementRepository(db)

		got, err := repo.ClaimNext(ctx, time.Minute)

		if err != nil || got != nil {
			t.Fatalf("unexpected result: %+v, %v", got, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("invalid_lease", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		repo := NewPlanRetirementRepository(db)

		for _, lease := range []time.Duration{
			0,
			-time.Second,
			time.Millisecond,
			16 * time.Minute,
		} {
			_, err := repo.ClaimNext(ctx, lease)

			if !errors.Is(err, ErrInvalidRetirementClaim) {
				t.Fatalf("invalid lease accepted: %v", lease)
			}
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("claim_database_failure", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		mock.ExpectQuery(
			`WITH candidate AS`,
		).WithArgs(int64(60)).
			WillReturnError(dbFailure)

		repo := NewPlanRetirementRepository(db)

		_, err = repo.ClaimNext(ctx, time.Minute)

		if !errors.Is(err, dbFailure) {
			t.Fatalf("unexpected error: %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	cases := []struct {
		name    string
		retry   bool
		rows    int64
		dbErr   error
		wantErr error
	}{
		{"successful_completion", false, 1, nil, nil},
		{"stale_completion", false, 0, nil, ErrInvalidRetirementClaim},
		{"completion_failure", false, 0, dbFailure, dbFailure},
		{"successful_retry", true, 1, nil, nil},
		{"stale_retry", true, 0, nil, ErrInvalidRetirementClaim},
		{"retry_failure", true, 0, dbFailure, dbFailure},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			pattern := `UPDATE subscription_plan_retirements[\s\S]*status = 'completed'`

			if tc.retry {
				pattern = `UPDATE subscription_plan_retirements[\s\S]*status = 'retry'[\s\S]*LEAST`
			}

			pattern += `[\s\S]*attempts = \$3[\s\S]*locked_until = \$4[\s\S]*locked_until > NOW`

			expectation := mock.ExpectExec(pattern).
				WithArgs(
					claim.ID,
					claim.PlanID,
					claim.Attempts,
					claim.LockedUntil,
				)

			if tc.dbErr != nil {
				expectation.WillReturnError(tc.dbErr)
			} else {
				expectation.WillReturnResult(
					sqlmock.NewResult(0, tc.rows),
				)
			}

			repo := NewPlanRetirementRepository(db)

			if tc.retry {
				err = repo.MarkRetry(ctx, claim)
			} else {
				err = repo.MarkCompleted(ctx, claim)
			}

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}

	t.Run("invalid_completion_and_retry", func(t *testing.T) {
		db, mock, err := sqlmock.New()
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()

		repo := NewPlanRetirementRepository(db)

		invalid := PlanRetirementClaim{}

		if !errors.Is(
			repo.MarkCompleted(ctx, invalid),
			ErrInvalidRetirementClaim,
		) {
			t.Fatal("invalid completion accepted")
		}

		if !errors.Is(
			repo.MarkRetry(ctx, invalid),
			ErrInvalidRetirementClaim,
		) {
			t.Fatal("invalid retry accepted")
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}
