package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_CreateCompany_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT role, COALESCE").
		WithArgs(25).
		WillReturnRows(sqlmock.NewRows([]string{
			"role", "account_family", "account_status",
		}).AddRow("cleaner", "duo", "active"))

	mock.ExpectQuery("INSERT INTO companies").
		WithArgs(uint(25), "duo", "Duo Team", "Two cleaners", sqlmock.AnyArg()).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(10, now, now),
		)

	mock.ExpectExec("INSERT INTO company_members").
		WithArgs(uint(10), uint(25), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	company := &Company{
		OwnerID:     25,
		AccountType: "duo",
		Name:        "Duo Team",
		Description: "Two cleaners",
	}

	err = repo.CreateCompany(context.Background(), company)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if company.ID != 10 {
		t.Fatalf("expected company ID 10, got %d", company.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func expectNonDuoAddMemberSetup(mock sqlmock.Sqlmock, planType string, usedSeats int) {
	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type", "cleaner_seat_limit",
			}).AddRow(planType, 3),
		)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT owner_id FROM companies WHERE id =").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).AddRow(25),
		)

	mock.ExpectQuery("SELECT id FROM users WHERE id =").
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(25),
		)

	mock.ExpectQuery("SELECT id, owner_id FROM companies WHERE id =").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	mock.ExpectQuery(`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\)`).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type", "cleaner_seat_limit",
			}).AddRow(planType, 3),
		)

	mock.ExpectQuery("SELECT COUNT").
		WithArgs(uint(10), planType).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(usedSeats),
		)
}

func TestSQLRepository_AddMember_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectNonDuoAddMemberSetup(mock, "company", 2)

	mock.ExpectExec("INSERT INTO company_members").
		WithArgs(uint(10), uint(8), "cleaner", sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	err = repo.AddMember(context.Background(), 10, 8, "cleaner")
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_AddMember_Duplicate(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectNonDuoAddMemberSetup(mock, "company", 1)

	mock.ExpectExec("INSERT INTO company_members").
		WithArgs(uint(10), uint(8), "cleaner", sqlmock.AnyArg()).
		WillReturnError(
			errors.New("duplicate key value violates unique constraint"),
		)

	mock.ExpectRollback()

	err = repo.AddMember(context.Background(), 10, 8, "cleaner")
	if !errors.Is(err, ErrMemberExists) {
		t.Fatalf("expected ErrMemberExists, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_AddMember_NonDuoSeatLimitReached(t *testing.T) {
	for _, planType := range []string{"company", "small_team"} {
		t.Run(planType, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			expectNonDuoAddMemberSetup(mock, planType, 3)
			mock.ExpectRollback()

			err = repo.AddMember(context.Background(), 10, 8, "cleaner")
			if !errors.Is(err, ErrSeatLimitReached) {
				t.Fatalf("expected ErrSeatLimitReached, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestSQLRepository_GetByID_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	now := time.Now().UTC()

	mock.ExpectQuery(
		regexp.QuoteMeta("SELECT"),
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id",
					"owner_id",
					"account_type",
					"name",
					"description",
					"created_at",
					"updated_at",
				},
			).AddRow(
				10,
				5,
				"company",
				"Wembi Cleaning Ltd",
				"East London",
				now,
				now,
			),
		)

	result, err :=
		repo.GetByID(
			context.Background(),
			10,
		)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result.ID != 10 {
		t.Fatalf(
			"expected company ID 10, got %d",
			result.ID,
		)
	}

	if result.OwnerID != 5 {
		t.Fatalf(
			"expected owner ID 5, got %d",
			result.OwnerID,
		)
	}

	if result.AccountType != "company" {
		t.Fatalf(
			"expected account type company, got %q",
			result.AccountType,
		)
	}
}

func TestSQLRepository_GetByID_UnclassifiedAccount(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now().UTC()

	mock.ExpectQuery(
		regexp.QuoteMeta("SELECT"),
	).
		WithArgs(uint(1)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id",
					"owner_id",
					"account_type",
					"name",
					"description",
					"created_at",
					"updated_at",
				},
			).AddRow(
				1,
				9,
				"",
				"Sparkle Cleaning Ltd",
				"",
				now,
				now,
			),
		)

	result, err := repo.GetByID(
		context.Background(),
		1,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected company")
	}

	if result.AccountType != "" {
		t.Fatalf(
			"expected unclassified account, got %q",
			result.AccountType,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_GetByID_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta("SELECT"),
	).
		WithArgs(uint(10)).
		WillReturnError(
			sql.ErrNoRows,
		)

	result, err :=
		repo.GetByID(
			context.Background(),
			10,
		)

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}

	if !errors.Is(
		err,
		ErrCompanyNotFound,
	) {
		t.Fatalf(
			"expected ErrCompanyNotFound, got %v",
			err,
		)
	}
}

func TestSQLRepository_GetMember_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	now := time.Now().UTC()

	mock.ExpectQuery(
		regexp.QuoteMeta("SELECT"),
	).
		WithArgs(
			uint(10),
			uint(8),
		).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id",
					"company_id",
					"user_id",
					"full_name",
					"role",
					"status",
					"is_verified",
					"reliability_score",
					"badge",
					"created_at",
				},
			).AddRow(
				2,
				10,
				8,
				"Sarah Cleaner",
				"cleaner",
				"active",
				true,
				94,
				"Elite Cleaner",
				now,
			),
		)

	result, err :=
		repo.GetMember(
			context.Background(),
			10,
			8,
		)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if result.UserID != 8 {
		t.Fatalf(
			"expected user ID 8, got %d",
			result.UserID,
		)
	}

	if result.Role != "cleaner" {
		t.Fatalf(
			"expected cleaner role, got %q",
			result.Role,
		)
	}

	if result.ReliabilityScore != 94 {
		t.Fatalf(
			"expected reliability 94, got %d",
			result.ReliabilityScore,
		)
	}
}

func TestSQLRepository_GetMember_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta("SELECT"),
	).
		WithArgs(
			uint(10),
			uint(8),
		).
		WillReturnError(
			sql.ErrNoRows,
		)

	result, err :=
		repo.GetMember(
			context.Background(),
			10,
			8,
		)

	if result != nil {
		t.Fatalf(
			"expected nil result, got %+v",
			result,
		)
	}

	if !errors.Is(
		err,
		ErrMemberNotFound,
	) {
		t.Fatalf(
			"expected ErrMemberNotFound, got %v",
			err,
		)
	}
}

func TestSQLRepository_ListMembers_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	now := time.Now().UTC()

	mock.ExpectQuery(
		regexp.QuoteMeta("SELECT"),
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"id",
					"company_id",
					"user_id",
					"full_name",
					"role",
					"status",
					"is_verified",
					"reliability_score",
					"badge",
					"created_at",
				},
			).
				AddRow(
					1,
					10,
					5,
					"Company Owner",
					"owner",
					"active",
					false,
					0,
					"New Cleaner",
					now,
				).
				AddRow(
					2,
					10,
					8,
					"Sarah Cleaner",
					"cleaner",
					"active",
					true,
					94,
					"Elite Cleaner",
					now,
				),
		)

	results, err :=
		repo.ListMembers(
			context.Background(),
			10,
		)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if len(results) != 2 {
		t.Fatalf(
			"expected 2 members, got %d",
			len(results),
		)
	}

	if results[0].Role != "owner" {
		t.Fatalf(
			"expected owner first, got %q",
			results[0].Role,
		)
	}
}

func TestSQLRepository_RemoveMember_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(
			"DELETE FROM company_members",
		),
	).
		WithArgs(
			uint(10),
			uint(8),
		).
		WillReturnResult(
			sqlmock.NewResult(
				0,
				1,
			),
		)

	err = repo.RemoveMember(
		context.Background(),
		10,
		8,
	)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}
}

func TestSQLRepository_RemoveMember_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(
			"DELETE FROM company_members",
		),
	).
		WithArgs(
			uint(10),
			uint(8),
		).
		WillReturnResult(
			sqlmock.NewResult(
				0,
				0,
			),
		)

	err = repo.RemoveMember(
		context.Background(),
		10,
		8,
	)

	if !errors.Is(
		err,
		ErrMemberNotFound,
	) {
		t.Fatalf(
			"expected ErrMemberNotFound, got %v",
			err,
		)
	}
}

func TestSQLRepository_CountActiveCleanerSeats_Success(
	t *testing.T,
) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT COUNT(*)",
		),
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"count"},
			).AddRow(
				2,
			),
		)

	count, err :=
		repo.CountActiveCleanerSeats(
			context.Background(),
			10,
		)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if count != 2 {
		t.Fatalf(
			"expected 2 active cleaner seats, got %d",
			count,
		)
	}
}

func TestSQLRepository_GetCleanerSeatLimit_Success(
	t *testing.T,
) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT.*AND paid\.status = 'active'`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"cleaner_seat_limit",
				},
			).AddRow(
				3,
			),
		)

	limit, err :=
		repo.GetCleanerSeatLimit(
			context.Background(),
			10,
		)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if limit != 3 {
		t.Fatalf(
			"expected seat limit 3, got %d",
			limit,
		)
	}
}

func TestSQLRepository_GetCleanerSeatLimit_NotFound(
	t *testing.T,
) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT.*AND paid\.status = 'active'`,
	).
		WithArgs(uint(10)).
		WillReturnError(
			sql.ErrNoRows,
		)

	limit, err :=
		repo.GetCleanerSeatLimit(
			context.Background(),
			10,
		)

	if limit != 0 {
		t.Fatalf(
			"expected limit 0, got %d",
			limit,
		)
	}

	if !errors.Is(
		err,
		ErrSeatPlanNotFound,
	) {
		t.Fatalf(
			"expected ErrSeatPlanNotFound, got %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateMemberStatus_Success(
	t *testing.T,
) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		regexp.QuoteMeta(
			"UPDATE company_members",
		),
	).
		WithArgs(
			"inactive",
			uint(10),
			uint(8),
		).
		WillReturnResult(
			sqlmock.NewResult(
				0,
				1,
			),
		)

	err = repo.UpdateMemberStatus(
		context.Background(),
		10,
		8,
		"inactive",
	)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}
}

func TestSQLRepository_UpdateMemberRole_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type", "cleaner_seat_limit",
			}).AddRow("company", 3),
		)

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT owner_id FROM companies WHERE id =").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).AddRow(25),
		)

	mock.ExpectQuery("SELECT id FROM users WHERE id =").
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(25),
		)

	mock.ExpectQuery("SELECT id, owner_id FROM companies WHERE id =").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	mock.ExpectQuery(`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\)`).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type", "cleaner_seat_limit",
			}).AddRow("company", 3),
		)

	mock.ExpectQuery("SELECT role, status").
		WithArgs(uint(10), uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role", "status",
			}).AddRow("cleaner", "active"),
		)

	mock.ExpectExec("UPDATE company_members").
		WithArgs("admin", uint(10), uint(8)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err = repo.UpdateMemberRole(
		context.Background(), 10, 8, "admin",
	)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
func TestSQLRepository_CountMembersByRoleAndStatus_Success(
	t *testing.T,
) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT COUNT(*)",
		),
	).
		WithArgs(
			uint(10),
			"cleaner",
			"active",
		).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"count"},
			).AddRow(
				3,
			),
		)

	count, err :=
		repo.CountMembersByRolesAndStatus(
			context.Background(),
			10,
			"cleaner",
			"active",
		)
	if err != nil {
		t.Fatalf(
			"expected no error, got %v",
			err,
		)
	}

	if count != 3 {
		t.Fatalf(
			"expected count 3, got %d",
			count,
		)
	}
}

func TestSQLRepository_GetCompanySubscriptionAccess_DuoSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT.*sp\.plan_type.*sp\.cleaner_seat_limit.*paid\.status = 'active'.*paid\.current_period_end > \(NOW\(\) AT TIME ZONE 'UTC'\).*paid\.cancel_at IS NULL.*paid\.cancel_at > \(NOW\(\) AT TIME ZONE 'UTC'\).*c\.account_type = sp\.plan_type.*sp\.plan_type IN`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"plan_type", "cleaner_seat_limit"},
			).AddRow("duo", 2),
		)

	access, err := repo.GetCompanySubscriptionAccess(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if access == nil {
		t.Fatal("expected subscription access, got nil")
	}

	if access.PlanType != "duo" {
		t.Fatalf("expected duo, got %q", access.PlanType)
	}

	if access.CleanerSeatLimit != 2 {
		t.Fatalf("expected 2 seats, got %d", access.CleanerSeatLimit)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_GetCompanySubscriptionAccess_NotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT.*sp\.plan_type.*sp\.cleaner_seat_limit.*paid\.status = 'active'.*paid\.current_period_end > \(NOW\(\) AT TIME ZONE 'UTC'\).*paid\.cancel_at IS NULL.*paid\.cancel_at > \(NOW\(\) AT TIME ZONE 'UTC'\).*c\.account_type = sp\.plan_type.*sp\.plan_type IN`,
	).
		WithArgs(uint(10)).
		WillReturnError(sql.ErrNoRows)

	access, err := repo.GetCompanySubscriptionAccess(
		context.Background(),
		10,
	)

	if access != nil {
		t.Fatalf("expected nil access, got %+v", access)
	}

	if !errors.Is(err, ErrSeatPlanNotFound) {
		t.Fatalf("expected ErrSeatPlanNotFound, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_CountActiveDuoSeats_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*role IN \('owner', 'cleaner'\).*status = 'active'`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"count"},
			).AddRow(2),
		)

	count, err := repo.CountActiveDuoSeats(
		context.Background(),
		10,
	)

	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if count != 2 {
		t.Fatalf("expected 2 active Duo seats, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_AddMember_DuoTransactionSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	// Existing AddMember subscription lookup.
	mock.ExpectQuery(
		"SELECT",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// Begin the Duo transaction.
	mock.ExpectBegin()

	// Retrieve the company owner.
	mock.ExpectQuery(
		"SELECT owner_id FROM companies WHERE id = \\$1",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).AddRow(25),
		)

	// Lock the owner first.
	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(25),
		)

	// Lock the company and verify ownership.
	mock.ExpectQuery(
		"SELECT id, owner_id FROM companies WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	// Recheck the subscription inside the transaction.
	mock.ExpectQuery(
		`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\).*c\.account_type = sp\.plan_type`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// The owner already occupies one seat.
	mock.ExpectQuery(
		"SELECT COUNT",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).
				AddRow(1),
		)

	// Add the second Duo member.
	mock.ExpectExec(
		"INSERT INTO company_members",
	).
		WithArgs(
			uint(10),
			uint(8),
			"cleaner",
			sqlmock.AnyArg(),
		).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	err = repo.AddMember(
		context.Background(),
		10,
		8,
		"cleaner",
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_AddMember_DuoSeatLimitReached(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	// Initial subscription lookup.
	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	mock.ExpectBegin()

	// Retrieve the company owner.
	mock.ExpectQuery(
		"SELECT owner_id FROM companies WHERE id = \\$1",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).AddRow(25),
		)

	// Lock the owner first.
	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(25),
		)

	// Lock the company and verify ownership.
	mock.ExpectQuery(
		"SELECT id, owner_id FROM companies WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	// Recheck the subscription inside the transaction.
	mock.ExpectQuery(
		`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\).*c\.account_type = sp\.plan_type`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// Both seats are already occupied.
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(2),
		)

	// No INSERT should occur.
	mock.ExpectRollback()

	err = repo.AddMember(
		context.Background(),
		10,
		8,
		"cleaner",
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateMemberStatus_DuoReactivationSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	// Initial subscription lookup.
	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	mock.ExpectBegin()

	// Retrieve the company owner.
	mock.ExpectQuery(
		"SELECT owner_id FROM companies WHERE id = \\$1",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).
				AddRow(25),
		)

	// Lock the owner first.
	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).
				AddRow(25),
		)

	// Lock the company and verify ownership.
	mock.ExpectQuery(
		"SELECT id, owner_id FROM companies WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	// Recheck subscription within the transaction.
	mock.ExpectQuery(
		`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\).*c\.account_type = sp\.plan_type`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// Verify the member is an inactive cleaner.
	mock.ExpectQuery(
		"SELECT role, status",
	).
		WithArgs(uint(10), uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role",
				"status",
			}).AddRow("cleaner", "inactive"),
		)

	// Only the owner currently occupies a seat.
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	// Reactivate the cleaner.
	mock.ExpectExec(
		"UPDATE company_members",
	).
		WithArgs(uint(10), uint(8)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err = repo.UpdateMemberStatus(
		context.Background(),
		10,
		8,
		"active",
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateMemberStatus_DuoSeatLimitReached(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	// Initial subscription lookup.
	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	mock.ExpectBegin()

	// Retrieve the company owner.
	mock.ExpectQuery(
		"SELECT owner_id FROM companies WHERE id = \\$1",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).
				AddRow(25),
		)

	// Lock the owner first.
	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).
				AddRow(25),
		)

	// Lock the company and verify ownership.
	mock.ExpectQuery(
		"SELECT id, owner_id FROM companies WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	// Recheck the active Duo subscription.
	mock.ExpectQuery(
		`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\).*c\.account_type = sp\.plan_type`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// The target cleaner is inactive.
	mock.ExpectQuery(
		"SELECT role, status",
	).
		WithArgs(uint(10), uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role",
				"status",
			}).AddRow("cleaner", "inactive"),
		)

	// Both seats are already occupied.
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(2),
		)

	// No UPDATE should occur.
	mock.ExpectRollback()

	err = repo.UpdateMemberStatus(
		context.Background(),
		10,
		8,
		"active",
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateMemberRole_DuoSeatLimitReached(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	// Initial subscription lookup.
	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	mock.ExpectBegin()

	// Retrieve the company owner.
	mock.ExpectQuery(
		"SELECT owner_id FROM companies WHERE id = \\$1",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).
				AddRow(25),
		)

	// Lock the owner first.
	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).
				AddRow(25),
		)

	// Lock the company and verify ownership.
	mock.ExpectQuery(
		"SELECT id, owner_id FROM companies WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	// Recheck subscription inside the transaction.
	mock.ExpectQuery(
		`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\).*c\.account_type = sp\.plan_type`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// Active member currently has a different role.
	mock.ExpectQuery("SELECT role, status").
		WithArgs(uint(10), uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role",
				"status",
			}).AddRow("admin", "active"),
		)

	// Owner and cleaner already occupy both seats.
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(2),
		)

	// No role UPDATE should occur.
	mock.ExpectRollback()

	err = repo.UpdateMemberRole(
		context.Background(),
		10,
		8,
		"cleaner",
	)

	if !errors.Is(err, ErrSeatLimitReached) {
		t.Fatalf(
			"expected ErrSeatLimitReached, got %v",
			err,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_UpdateMemberRole_DuoSuccess(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	// Initial subscription lookup.
	mock.ExpectQuery("SELECT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	mock.ExpectBegin()

	// Retrieve the company owner.
	mock.ExpectQuery(
		"SELECT owner_id FROM companies WHERE id = \\$1",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).
				AddRow(25),
		)

	// Lock the owner first.
	mock.ExpectQuery(
		"SELECT id FROM users WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(25)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).
				AddRow(25),
		)

	// Lock the company and verify ownership.
	mock.ExpectQuery(
		"SELECT id, owner_id FROM companies WHERE id = \\$1 FOR UPDATE",
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "owner_id"}).
				AddRow(10, 25),
		)

	// Recheck the active subscription.
	mock.ExpectQuery(
		`(?s)SELECT.*sp\.plan_type.*sp\.cleaner_seat_limit.*paid\.status = 'active'.*paid\.current_period_end > \(NOW\(\) AT TIME ZONE 'UTC'\).*paid\.cancel_at IS NULL.*paid\.cancel_at > \(NOW\(\) AT TIME ZONE 'UTC'\).*c\.account_type = sp\.plan_type.*sp\.plan_type IN`,
	).
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"plan_type",
				"cleaner_seat_limit",
			}).AddRow("duo", 2),
		)

	// Existing active member has a legacy admin role.
	mock.ExpectQuery("SELECT role, status").
		WithArgs(uint(10), uint(8)).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role",
				"status",
			}).AddRow("admin", "active"),
		)

	// Only the owner occupies a Duo seat.
	mock.ExpectQuery("SELECT COUNT").
		WithArgs(uint(10)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	// Change the member to cleaner.
	mock.ExpectExec("UPDATE company_members").
		WithArgs("cleaner", uint(10), uint(8)).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectCommit()

	err = repo.UpdateMemberRole(
		context.Background(),
		10,
		8,
		"cleaner",
	)
	if err != nil {
		t.Fatalf("expected no error, got %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestSQLRepository_CreateCompanyWithOwner_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT role, COALESCE").
		WithArgs(25).
		WillReturnRows(sqlmock.NewRows([]string{
			"role", "account_family", "account_status",
		}).AddRow("cleaner", "duo", "active"))

	mock.ExpectQuery("INSERT INTO companies").
		WithArgs(uint(25), "duo", "Duo Team", "Two cleaners", sqlmock.AnyArg()).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(10, now, now),
		)

	mock.ExpectExec("INSERT INTO company_members").
		WithArgs(uint(10), uint(25), sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	company := &Company{
		OwnerID:     25,
		AccountType: "duo",
		Name:        "Duo Team",
		Description: "Two cleaners",
	}

	err = repo.CreateCompanyWithOwner(context.Background(), company)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if company.ID != 10 {
		t.Fatalf("expected company ID 10, got %d", company.ID)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_CreateCompanyWithOwner_Rollback(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)
	now := time.Now()

	mock.ExpectBegin()

	mock.ExpectQuery("SELECT role, COALESCE").
		WithArgs(25).
		WillReturnRows(sqlmock.NewRows([]string{
			"role", "account_family", "account_status",
		}).AddRow("cleaner", "duo", "active"))

	mock.ExpectQuery("INSERT INTO companies").
		WithArgs(uint(25), "duo", "Duo Team", "Two cleaners", sqlmock.AnyArg()).
		WillReturnRows(
			sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(10, now, now),
		)

	mock.ExpectExec("INSERT INTO company_members").
		WithArgs(uint(10), uint(25), sqlmock.AnyArg()).
		WillReturnError(errors.New("membership insert failed"))

	mock.ExpectRollback()

	company := &Company{
		OwnerID:     25,
		AccountType: "duo",
		Name:        "Duo Team",
		Description: "Two cleaners",
	}

	err = repo.CreateCompanyWithOwner(context.Background(), company)
	if err == nil {
		t.Fatal("expected an error when owner membership insertion fails")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_NonDuoSeatUpdates_SeatLimitReached(t *testing.T) {
	for _, plan := range []string{"small_team", "company"} {
		operations := []string{"reactivate", "promote"}
		if plan == "company" {
			operations = []string{"reactivate"}
		}
		for _, operation := range operations {
			t.Run(plan+"/"+operation, func(t *testing.T) {
				if plan == "company" && operation == "promote" {
					// An active company administrator already occupies
					// a seat. This transition belongs in the success test.
					return
				}
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()

				repo := NewSQLRepository(db)

				mock.ExpectQuery("SELECT").
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"plan_type", "cleaner_seat_limit"},
					).AddRow(plan, 3))

				mock.ExpectBegin()

				mock.ExpectQuery("SELECT owner_id FROM companies").
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"owner_id"},
					).AddRow(25))

				mock.ExpectQuery("SELECT id FROM users").
					WithArgs(uint(25)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"id"},
					).AddRow(25))

				mock.ExpectQuery("SELECT id, owner_id FROM companies").
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"id", "owner_id"},
					).AddRow(10, 25))

				mock.ExpectQuery(`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\)`).
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"plan_type", "cleaner_seat_limit"},
					).AddRow(plan, 3))

				role, status := "cleaner", "inactive"
				if operation == "promote" {
					role, status = "admin", "active"
				}

				mock.ExpectQuery("SELECT role, status").
					WithArgs(uint(10), uint(8)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"role", "status"},
					).AddRow(role, status))

				mock.ExpectQuery("SELECT COUNT").
					WithArgs(uint(10), plan).
					WillReturnRows(sqlmock.NewRows(
						[]string{"count"},
					).AddRow(3))

				mock.ExpectRollback()

				if operation == "reactivate" {
					err = repo.UpdateMemberStatus(
						context.Background(), 10, 8, "active",
					)
				} else {
					err = repo.UpdateMemberRole(
						context.Background(), 10, 8, "cleaner",
					)
				}

				if !errors.Is(err, ErrSeatLimitReached) {
					t.Fatalf("expected ErrSeatLimitReached, got %v", err)
				}

				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}

func TestSQLRepository_NonDuoSeatUpdates_Success(t *testing.T) {
	for _, plan := range []string{"small_team", "company"} {
		for _, operation := range []string{"reactivate", "promote"} {
			t.Run(plan+"/"+operation, func(t *testing.T) {
				db, mock, err := sqlmock.New()
				if err != nil {
					t.Fatal(err)
				}
				defer db.Close()

				repo := NewSQLRepository(db)

				mock.ExpectQuery("SELECT").
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"plan_type", "cleaner_seat_limit"},
					).AddRow(plan, 3))

				mock.ExpectBegin()

				mock.ExpectQuery("SELECT owner_id FROM companies").
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"owner_id"},
					).AddRow(25))

				mock.ExpectQuery("SELECT id FROM users").
					WithArgs(uint(25)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"id"},
					).AddRow(25))

				mock.ExpectQuery("SELECT id, owner_id FROM companies").
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"id", "owner_id"},
					).AddRow(10, 25))

				mock.ExpectQuery(`(?s)SELECT sp\.plan_type, \(CASE WHEN sp\.plan_type = 'company' AND sp\.subscription_tier IN .*company_paid_seat_entitlements.*pse\.plan_id = sp\.id.*pse\.stripe_subscription_id = us\.stripe_subscription_id.*pse\.billing_interval = sp\.billing_interval.*pse\.paid_period_end > NOW\(\).*pse\.paid_period_end <= us\.current_period_end.*ELSE sp\.cleaner_seat_limit END\)`).
					WithArgs(uint(10)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"plan_type", "cleaner_seat_limit"},
					).AddRow(plan, 3))

				role, status := "cleaner", "inactive"
				if operation == "promote" {
					role, status = "admin", "active"
				}

				mock.ExpectQuery("SELECT role, status").
					WithArgs(uint(10), uint(8)).
					WillReturnRows(sqlmock.NewRows(
						[]string{"role", "status"},
					).AddRow(role, status))

				if plan != "company" || operation != "promote" {
					mock.ExpectQuery("SELECT COUNT").
						WithArgs(uint(10), plan).
						WillReturnRows(sqlmock.NewRows(
							[]string{"count"},
						).AddRow(2))
				}

				field, value := "status", "active"
				if operation == "promote" {
					field, value = "role", "cleaner"
				}

				mock.ExpectExec(
					"UPDATE company_members SET "+field,
				).
					WithArgs(value, uint(10), uint(8)).
					WillReturnResult(sqlmock.NewResult(0, 1))

				mock.ExpectCommit()

				if operation == "reactivate" {
					err = repo.UpdateMemberStatus(
						context.Background(), 10, 8, "active",
					)
				} else {
					err = repo.UpdateMemberRole(
						context.Background(), 10, 8, "cleaner",
					)
				}

				if err != nil {
					t.Fatalf("expected success, got %v", err)
				}

				if err := mock.ExpectationsWereMet(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
