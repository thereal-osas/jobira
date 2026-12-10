package jobs

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestLegacyMutationIdentitySecurity(t *testing.T) {
	operations := []string{
		"update",
		"protected_update",
		"delete",
	}

	identities := []string{
		"missing_identity",
		"zero_actor",
		"cancelled_context",
	}

	for _, operation := range operations {
		for _, identityCase := range identities {
			t.Run(operation+"/"+identityCase, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()

				repo := NewSQLRepository(db)
				ctx := context.Background()
				expected := ErrForbidden

				switch identityCase {
				case "zero_actor":
					ctx = identity.WithUser(
						ctx,
						identity.UserIdentity{
							UserID: 0,
							Role:   "admin",
						},
					)

				case "cancelled_context":
					cancelled, cancel := context.WithCancel(ctx)
					cancel()
					ctx = cancelled
					expected = context.Canceled
				}

				version := time.Now().UTC().Truncate(time.Microsecond)

				job := &Job{
					ID:          42,
					ClientID:    7,
					JobPurpose:  "personal_cleaning",
					JobType:     "domestic",
					ListingType: "shift",
					Status:      StatusOpen,
					UpdatedAt:   version,
				}

				switch operation {
				case "update":
					err = repo.Update(ctx, job)

				case "protected_update":
					err = repo.UpdateProtected(
						ctx, job, StatusOpen, version,
					)

				case "delete":
					err = repo.Delete(ctx, 42)
				}

				if !errors.Is(err, expected) {
					t.Fatalf(
						"expected %v, got %v",
						expected, err,
					)
				}

				if !job.UpdatedAt.Equal(version) {
					t.Fatal("rejected operation changed job version")
				}

				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestLegacyMutationForgedRoleSecurity(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	ctx := identity.WithUser(
		context.Background(),
		identity.UserIdentity{
			UserID: 8,
			Role:   "admin",
		},
	)

	version := time.Now().UTC().Truncate(time.Microsecond)

	mock.ExpectBegin()

	mock.ExpectQuery(
		`SELECT id, client_id, company_id,\s+property_id,[\s\S]*FROM jobs\s+WHERE id = \$1\s+FOR UPDATE`,
	).WithArgs(uint(42)).WillReturnRows(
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

	mock.ExpectQuery(
		`SELECT role, account_status\s+FROM users\s+WHERE id = \$1\s+FOR SHARE`,
	).WithArgs(uint(8)).WillReturnRows(
		sqlmock.NewRows([]string{
			"role",
			"account_status",
		}).AddRow("client", "active"),
	)

	mock.ExpectRollback()

	err = repo.Delete(ctx, 42)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected forged role rejection, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
