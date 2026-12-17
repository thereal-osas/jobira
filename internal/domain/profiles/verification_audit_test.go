package profiles

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func profileAuditContext() context.Context {
	return identity.WithUser(
		context.Background(),
		identity.UserIdentity{
			UserID: 99,
			Role:   "admin",
		},
	)
}

func expectProfileVerificationLock(
	mock sqlmock.Sqlmock,
	userID uint,
	status string,
	verified bool,
) {
	mock.ExpectQuery(
		`SELECT verification_status, is_verified FROM cleaner_profiles WHERE user_id = \$1 FOR UPDATE`,
	).
		WithArgs(userID).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"verification_status",
				"is_verified",
			}).AddRow(status, verified),
		)
}

func expectProfileVerificationUpdate(
	mock sqlmock.Sqlmock,
	userID uint,
	status string,
	verified bool,
) *sqlmock.ExpectedExec {
	// Turning the badge on first checks for an approved ID.
	if verified {
		mock.ExpectQuery(`(?s)SELECT EXISTS.*verification_type = 'id_check'`).
			WithArgs(userID).
			WillReturnRows(sqlmock.NewRows([]string{"exists"}).AddRow(true))
	}

	return mock.ExpectExec(
		`(?s)UPDATE cleaner_profiles.*verification_status = \$1.*WHERE user_id = \$4`,
	).
		WithArgs(
			status,
			verified,
			sqlmock.AnyArg(),
			userID,
		)
}

func expectProfileAuditInsert(
	mock sqlmock.Sqlmock,
	previousState string,
	newState string,
) *sqlmock.ExpectedExec {
	return mock.ExpectExec("INSERT INTO admin_audit_logs").
		WithArgs(
			uint(99),
			"profile.verification.update",
			"user",
			uint(10),
			"",
			previousState,
			newState,
		)
}

func TestSQLRepository_UpdateVerificationStatus_Success(t *testing.T) {
	tests := []struct {
		name             string
		previousStatus   string
		previousVerified bool
		newStatus        string
		newVerified      bool
		previousState    string
		newState         string
	}{
		{
			name:             "approve verification",
			previousStatus:   "pending",
			previousVerified: false,
			newStatus:        "verified",
			newVerified:      true,
			previousState:    `{"is_verified":"false","verification_status":"pending"}`,
			newState:         `{"is_verified":"true","verification_status":"verified"}`,
		},
		{
			name:             "remove verification",
			previousStatus:   "verified",
			previousVerified: true,
			newStatus:        "pending",
			newVerified:      false,
			previousState:    `{"is_verified":"true","verification_status":"verified"}`,
			newState:         `{"is_verified":"false","verification_status":"pending"}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, mock, cleanup := newProfilesRepositoryTest(t)
			defer cleanup()

			mock.ExpectBegin()

			expectProfileVerificationLock(
				mock, 10,
				tt.previousStatus,
				tt.previousVerified,
			)

			expectProfileVerificationUpdate(
				mock, 10,
				tt.newStatus,
				tt.newVerified,
			).WillReturnResult(sqlmock.NewResult(0, 1))

			expectProfileAuditInsert(
				mock,
				tt.previousState,
				tt.newState,
			).WillReturnResult(sqlmock.NewResult(1, 1))

			mock.ExpectCommit()

			err := repository.UpdateVerificationStatus(
				profileAuditContext(),
				10,
				tt.newStatus,
				tt.newVerified,
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestSQLRepository_UpdateVerificationStatus_NotFound(t *testing.T) {
	repository, mock, cleanup := newProfilesRepositoryTest(t)
	defer cleanup()

	mock.ExpectBegin()

	mock.ExpectQuery(
		`SELECT verification_status, is_verified FROM cleaner_profiles WHERE user_id = \$1 FOR UPDATE`,
	).
		WithArgs(uint(999)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"verification_status",
				"is_verified",
			}),
		)

	mock.ExpectRollback()

	err := repository.UpdateVerificationStatus(
		profileAuditContext(),
		999,
		"verified",
		true,
	)

	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("expected ErrProfileNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateVerificationStatus_UpdateFailure(t *testing.T) {
	repository, mock, cleanup := newProfilesRepositoryTest(t)
	defer cleanup()

	updateErr := errors.New("verification update failed")

	mock.ExpectBegin()

	expectProfileVerificationLock(
		mock, 10, "pending", false,
	)

	expectProfileVerificationUpdate(
		mock, 10, "verified", true,
	).WillReturnError(updateErr)

	mock.ExpectRollback()

	err := repository.UpdateVerificationStatus(
		profileAuditContext(),
		10,
		"verified",
		true,
	)

	if !errors.Is(err, updateErr) {
		t.Fatalf("expected update failure, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateVerificationStatus_AuditFailure(t *testing.T) {
	repository, mock, cleanup := newProfilesRepositoryTest(t)
	defer cleanup()

	auditErr := errors.New("audit storage unavailable")

	mock.ExpectBegin()

	expectProfileVerificationLock(
		mock, 10, "pending", false,
	)

	expectProfileVerificationUpdate(
		mock, 10, "verified", true,
	).WillReturnResult(sqlmock.NewResult(0, 1))

	expectProfileAuditInsert(
		mock,
		`{"is_verified":"false","verification_status":"pending"}`,
		`{"is_verified":"true","verification_status":"verified"}`,
	).WillReturnError(auditErr)

	mock.ExpectRollback()

	err := repository.UpdateVerificationStatus(
		profileAuditContext(),
		10,
		"verified",
		true,
	)

	if !errors.Is(err, auditErr) {
		t.Fatalf("expected audit failure, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateVerificationStatus_ZeroRows(t *testing.T) {
	repository, mock, cleanup := newProfilesRepositoryTest(t)
	defer cleanup()

	mock.ExpectBegin()

	expectProfileVerificationLock(
		mock, 10, "pending", false,
	)

	expectProfileVerificationUpdate(
		mock, 10, "verified", true,
	).WillReturnResult(sqlmock.NewResult(0, 0))

	mock.ExpectRollback()

	err := repository.UpdateVerificationStatus(
		profileAuditContext(),
		10,
		"verified",
		true,
	)

	if !errors.Is(err, ErrProfileNotFound) {
		t.Fatalf("expected ErrProfileNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_UpdateVerificationStatus_RequiresAdmin(t *testing.T) {
	tests := []struct {
		name string
		ctx  context.Context
	}{
		{
			name: "missing identity",
			ctx:  context.Background(),
		},
		{
			name: "cleaner identity",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					UserID: 10,
					Role:   "cleaner",
				},
			),
		},
		{
			name: "client identity",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					UserID: 20,
					Role:   "client",
				},
			),
		},
		{
			name: "zero administrator ID",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					Role: "admin",
				},
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repository, mock, cleanup := newProfilesRepositoryTest(t)
			defer cleanup()

			err := repository.UpdateVerificationStatus(
				tt.ctx,
				10,
				"verified",
				true,
			)

			if err == nil ||
				err.Error() != "authenticated administrator required" {
				t.Fatalf("expected administrator identity error, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
