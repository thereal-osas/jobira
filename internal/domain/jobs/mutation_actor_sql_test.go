package jobs

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTransactionalMutationActorSecurity(t *testing.T) {
	workspace := uint(20)
	invalidWorkspace := uint(0)
	databaseFailure := errors.New("database unavailable")

	cases := []struct {
		name           string
		actor          uint
		owner          uint
		company        *uint
		role           string
		status         string
		workspaceOwner uint
		memberRole     string
		memberStatus   string
		actorError     error
		workspaceError error
		memberError    error
		expected       error
	}{
		{
			name:  "direct_owner",
			actor: 7, owner: 7,
			role: "client", status: "active",
		},
		{
			name:  "direct_outsider",
			actor: 8, owner: 7,
			role: "client", status: "active",
			expected: ErrForbidden,
		},
		{
			name:  "active_platform_admin",
			actor: 9, owner: 7,
			role: "admin", status: "active",
		},
		{
			name:  "suspended_platform_admin",
			actor: 9, owner: 7,
			role: "admin", status: "suspended",
			expected: ErrForbidden,
		},
		{
			name:  "suspended_owner",
			actor: 7, owner: 7,
			role: "client", status: "suspended",
			expected: ErrForbidden,
		},
		{
			name:  "missing_actor",
			actor: 7, owner: 7,
			actorError: sql.ErrNoRows,
			expected:   ErrForbidden,
		},
		{
			name:  "actor_database_failure",
			actor: 7, owner: 7,
			actorError: databaseFailure,
			expected:   databaseFailure,
		},
		{
			name:  "workspace_owner",
			actor: 7, owner: 8,
			company: &workspace,
			role:    "company", status: "active",
			workspaceOwner: 7,
		},
		{
			name:  "workspace_admin",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberRole:     "admin",
			memberStatus:   "active",
		},
		{
			name:  "workspace_owner_member",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberRole:     "owner",
			memberStatus:   "active",
		},
		{
			name:  "workspace_cleaner_denied",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberRole:     "cleaner",
			memberStatus:   "active",
			expected:       ErrForbidden,
		},
		{
			name:  "workspace_revoked_admin",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberRole:     "admin",
			memberStatus:   "inactive",
			expected:       ErrForbidden,
		},
		{
			name:  "workspace_missing_membership",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberError:    sql.ErrNoRows,
			expected:       ErrForbidden,
		},
		{
			name:  "workspace_original_creator_revoked",
			actor: 8, owner: 8,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberError:    sql.ErrNoRows,
			expected:       ErrForbidden,
		},
		{
			name:  "workspace_missing",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceError: sql.ErrNoRows,
			expected:       ErrForbidden,
		},
		{
			name:  "workspace_database_failure",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceError: databaseFailure,
			expected:       databaseFailure,
		},
		{
			name:  "workspace_membership_database_failure",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "active",
			workspaceOwner: 7,
			memberError:    databaseFailure,
			expected:       databaseFailure,
		},
		{
			name:  "workspace_platform_admin",
			actor: 9, owner: 7,
			company: &workspace,
			role:    "admin", status: "active",
		},
		{
			name:  "workspace_suspended_actor",
			actor: 8, owner: 7,
			company: &workspace,
			role:    "cleaner", status: "suspended",
			expected: ErrForbidden,
		},
		{
			name:  "invalid_workspace",
			actor: 8, owner: 7,
			company:  &invalidWorkspace,
			expected: ErrForbidden,
		},
		{
			name:     "zero_actor",
			owner:    7,
			expected: ErrInvalidInput,
		},
		{
			name:     "zero_owner",
			actor:    7,
			expected: ErrInvalidInput,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			tx, err := db.BeginTx(
				context.Background(), nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			validInput := tc.actor != 0 &&
				tc.owner != 0 &&
				(tc.company == nil || *tc.company != 0)

			if validInput {
				query := mock.ExpectQuery(
					`SELECT role, account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(tc.actor)

				if tc.actorError != nil {
					query.WillReturnError(tc.actorError)
				} else {
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{"role", "account_status"},
						).AddRow(tc.role, tc.status),
					)
				}

				if tc.actorError == nil &&
					tc.status == "active" &&
					tc.role != "admin" &&
					tc.company != nil {

					query := mock.ExpectQuery(
						`SELECT owner_id\s+FROM companies\s+WHERE id = \$1\s+FOR SHARE`,
					).WithArgs(*tc.company)

					if tc.workspaceError != nil {
						query.WillReturnError(
							tc.workspaceError,
						)
					} else {
						query.WillReturnRows(
							sqlmock.NewRows(
								[]string{"owner_id"},
							).AddRow(tc.workspaceOwner),
						)
					}

					if tc.workspaceError == nil &&
						tc.workspaceOwner != tc.actor {

						query := mock.ExpectQuery(
							`SELECT role, status\s+FROM company_members\s+WHERE company_id = \$1\s+AND user_id = \$2\s+FOR SHARE`,
						).WithArgs(
							*tc.company, tc.actor,
						)

						if tc.memberError != nil {
							query.WillReturnError(
								tc.memberError,
							)
						} else {
							query.WillReturnRows(
								sqlmock.NewRows(
									[]string{"role", "status"},
								).AddRow(
									tc.memberRole,
									tc.memberStatus,
								),
							)
						}
					}
				}
			}

			mock.ExpectRollback()

			err = authorizeTransactionalMutationActor(
				context.Background(),
				tx,
				mutationActor{ID: tc.actor},
				tc.owner,
				tc.company,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestTransactionalMutationActorInputSecurity(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectBegin()

	tx, err := db.Begin()
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	actor := mutationActor{ID: 7}

	t.Run("nil_context", func(t *testing.T) {
		err := authorizeTransactionalMutationActor(
			nil, tx, actor, 7, nil,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("nil_transaction", func(t *testing.T) {
		err := authorizeTransactionalMutationActor(
			context.Background(), nil, actor, 7, nil,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		err := authorizeTransactionalMutationActor(
			ctx, tx, actor, 7, nil,
		)

		if !errors.Is(err, context.Canceled) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	mock.ExpectRollback()

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
