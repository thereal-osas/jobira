package jobs

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestMutationTransactionRejectionSecurity(t *testing.T) {
	version := time.Now().UTC().Truncate(time.Microsecond)
	databaseFailure := errors.New("mutation database failure")

	cases := []struct {
		name             string
		deletion         bool
		actor            uint
		role             string
		accountStatus    string
		expectedStatus   string
		expectedVersion  time.Time
		candidateOwner   uint
		candidatePurpose string
		lockError        error
		actorError       error
		expected         error
	}{
		{
			name:          "update_outsider",
			actor:         8,
			role:          "client",
			accountStatus: "active",
			expected:      ErrForbidden,
		},
		{
			name:          "delete_outsider",
			deletion:      true,
			actor:         8,
			role:          "client",
			accountStatus: "active",
			expected:      ErrForbidden,
		},
		{
			name:          "update_suspended_owner",
			actor:         7,
			role:          "client",
			accountStatus: "suspended",
			expected:      ErrForbidden,
		},
		{
			name:          "delete_suspended_admin",
			deletion:      true,
			actor:         9,
			role:          "admin",
			accountStatus: "suspended",
			expected:      ErrForbidden,
		},
		{
			name:       "update_missing_actor",
			actor:      7,
			actorError: sql.ErrNoRows,
			expected:   ErrForbidden,
		},
		{
			name:       "delete_missing_actor",
			deletion:   true,
			actor:      7,
			actorError: sql.ErrNoRows,
			expected:   ErrForbidden,
		},
		{
			name:      "update_missing_job",
			actor:     7,
			lockError: sql.ErrNoRows,
			expected:  ErrJobNotFound,
		},
		{
			name:      "delete_missing_job",
			deletion:  true,
			actor:     7,
			lockError: sql.ErrNoRows,
			expected:  ErrJobNotFound,
		},
		{
			name:      "update_job_lock_failure",
			actor:     7,
			lockError: databaseFailure,
			expected:  databaseFailure,
		},
		{
			name:       "delete_actor_database_failure",
			deletion:   true,
			actor:      7,
			actorError: databaseFailure,
			expected:   databaseFailure,
		},
		{
			name:           "update_stale_status",
			actor:          7,
			role:           "client",
			accountStatus:  "active",
			expectedStatus: StatusPaused,
			expected:       ErrConcurrentJobUpdate,
		},
		{
			name:            "update_stale_version",
			actor:           7,
			role:            "client",
			accountStatus:   "active",
			expectedVersion: version.Add(-time.Second),
			expected:        ErrConcurrentJobUpdate,
		},
		{
			name:           "update_forged_owner",
			actor:          7,
			role:           "client",
			accountStatus:  "active",
			candidateOwner: 99,
			expected:       ErrForbidden,
		},
		{
			name:             "update_changed_purpose",
			actor:            7,
			role:             "client",
			accountStatus:    "active",
			candidatePurpose: "commercial_cleaning",
			expected:         ErrForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)
			ctx := context.Background()

			mock.ExpectBegin()

			lock := mock.ExpectQuery(
				`SELECT id, client_id, company_id,\s+property_id,[\s\S]*FROM jobs\s+WHERE id = \$1\s+FOR UPDATE`,
			).WithArgs(uint(42))

			if tc.lockError != nil {
				lock.WillReturnError(tc.lockError)
			} else {
				lock.WillReturnRows(
					sqlmock.NewRows([]string{
						"id",
						"client_id",
						"company_id",
						"property_id",
						"job_purpose",
						"job_type",
						"listing_type",
						"status",
						"updated_at",
					}).AddRow(
						42, 7, nil, nil,
						"personal_cleaning",
						"domestic",
						"shift",
						StatusOpen,
						version,
					),
				)

				actor := mock.ExpectQuery(
					`SELECT role, account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(tc.actor)

				if tc.actorError != nil {
					actor.WillReturnError(tc.actorError)
				} else {
					actor.WillReturnRows(
						sqlmock.NewRows([]string{
							"role",
							"account_status",
						}).AddRow(
							tc.role,
							tc.accountStatus,
						),
					)
				}
			}

			mock.ExpectRollback()

			if tc.deletion {
				err = repo.DeleteAs(ctx, tc.actor, 42)
			} else {
				owner := tc.candidateOwner
				if owner == 0 {
					owner = 7
				}

				purpose := tc.candidatePurpose
				if purpose == "" {
					purpose = "personal_cleaning"
				}

				expectedStatus := tc.expectedStatus
				if expectedStatus == "" {
					expectedStatus = StatusOpen
				}

				expectedVersion := tc.expectedVersion
				if expectedVersion.IsZero() {
					expectedVersion = version
				}

				job := &Job{
					ID:          42,
					ClientID:    owner,
					JobPurpose:  purpose,
					Title:       "Security fixture",
					Description: "Mutation rejection test",
					Location:    "London",
					JobType:     "domestic",
					ListingType: "shift",
					Status:      StatusPaused,
					UpdatedAt:   version,
				}

				err = repo.UpdateProtectedAs(
					ctx,
					tc.actor,
					job,
					expectedStatus,
					expectedVersion,
					false,
				)

				if !job.UpdatedAt.Equal(version) {
					t.Fatal("rejected mutation changed job version")
				}
			}

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
