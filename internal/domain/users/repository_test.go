package users

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestNewSQLRepository(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed creating mock db: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	if repo == nil {
		t.Fatal("expected repository")
	}
}

func TestSQLRepository_GetByID_SuccessActive(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	rows := sqlmock.NewRows(
		[]string{
			"id",
			"full_name",
			"email",
			"role",
			"account_status",
			"suspension_reason",
			"suspended_by",
			"suspended_at",
			"public_code",
			"created_at",
			"updated_at",
		},
	).AddRow(
		1,
		"John Cleaner",
		"john@test.com",
		"cleaner",
		"active",
		"",
		nil,
		"",
		"JB-7KQ4M",
		"2026-01-01",
		"2026-01-02",
	)

	mock.ExpectQuery(
		"SELECT[[:space:]]+id,[[:space:]]+full_name,[[:space:]]+email,[[:space:]]+role,[[:space:]]+account_status",
	).
		WithArgs(1).
		WillReturnRows(rows)

	user, err := repo.GetByID(
		context.Background(),
		1,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if user.ID != 1 {
		t.Fatalf("expected id 1 got %d", user.ID)
	}

	if user.AccountStatus != "active" {
		t.Fatalf(
			"expected active got %s",
			user.AccountStatus,
		)
	}

	if user.SuspendedBy != nil {
		t.Fatal("expected suspended_by to be nil")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_GetByID_SuccessSuspended(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	rows := sqlmock.NewRows(
		[]string{
			"id",
			"full_name",
			"email",
			"role",
			"account_status",
			"suspension_reason",
			"suspended_by",
			"suspended_at",
			"public_code",
			"created_at",
			"updated_at",
		},
	).AddRow(
		10,
		"Test Cleaner",
		"cleaner@test.com",
		"user",
		"suspended",
		"Repeated no-shows",
		14,
		"2026-09-18 19:30:00",
		"JB-7KQ4M",
		"2026-01-01",
		"2026-09-18",
	)

	mock.ExpectQuery(
		"SELECT[[:space:]]+id,[[:space:]]+full_name,[[:space:]]+email,[[:space:]]+role,[[:space:]]+account_status",
	).
		WithArgs(10).
		WillReturnRows(rows)

	user, err := repo.GetByID(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if user.AccountStatus != "suspended" {
		t.Fatalf(
			"expected suspended got %s",
			user.AccountStatus,
		)
	}

	if user.SuspensionReason != "Repeated no-shows" {
		t.Fatalf(
			"unexpected suspension reason: %s",
			user.SuspensionReason,
		)
	}

	if user.SuspendedBy == nil {
		t.Fatal("expected suspended_by")
	}

	if *user.SuspendedBy != 14 {
		t.Fatalf(
			"expected suspended_by 14 got %d",
			*user.SuspendedBy,
		)
	}

	if user.SuspendedAt == "" {
		t.Fatal("expected suspended_at")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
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
		"SELECT[[:space:]]+id,[[:space:]]+full_name,[[:space:]]+email,[[:space:]]+role,[[:space:]]+account_status",
	).
		WithArgs(1).
		WillReturnError(sql.ErrNoRows)

	_, err = repo.GetByID(
		context.Background(),
		1,
	)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf(
			"expected ErrUserNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_GetByID_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("database failed")

	mock.ExpectQuery(
		"SELECT[[:space:]]+id,[[:space:]]+full_name,[[:space:]]+email,[[:space:]]+role,[[:space:]]+account_status",
	).
		WithArgs(1).
		WillReturnError(expectedErr)

	_, err = repo.GetByID(
		context.Background(),
		1,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_Suspend_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		"UPDATE users[[:space:]]+SET[[:space:]]+account_status = 'suspended'",
	).
		WithArgs(
			"Repeated no-shows",
			uint(14),
			sqlmock.AnyArg(),
			uint(10),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	err = repo.Suspend(
		context.Background(),
		10,
		14,
		"Repeated no-shows",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_Suspend_UserNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		"UPDATE users[[:space:]]+SET[[:space:]]+account_status = 'suspended'",
	).
		WithArgs(
			"Repeated no-shows",
			uint(14),
			sqlmock.AnyArg(),
			uint(999),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	err = repo.Suspend(
		context.Background(),
		999,
		14,
		"Repeated no-shows",
	)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf(
			"expected ErrUserNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_Suspend_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("database failed")

	mock.ExpectExec(
		"UPDATE users[[:space:]]+SET[[:space:]]+account_status = 'suspended'",
	).
		WithArgs(
			"Repeated no-shows",
			uint(14),
			sqlmock.AnyArg(),
			uint(10),
		).
		WillReturnError(expectedErr)

	err = repo.Suspend(
		context.Background(),
		10,
		14,
		"Repeated no-shows",
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_Reactivate_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		"UPDATE users[[:space:]]+SET[[:space:]]+account_status = 'active',[[:space:]]+updated_at = \\$1[[:space:]]+WHERE id = \\$2",
	).
		WithArgs(
			sqlmock.AnyArg(),
			uint(10),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 1),
		)

	err = repo.Reactivate(
		context.Background(),
		10,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_Reactivate_UserNotFound(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectExec(
		"UPDATE users[[:space:]]+SET[[:space:]]+account_status = 'active'",
	).
		WithArgs(
			sqlmock.AnyArg(),
			uint(999),
		).
		WillReturnResult(
			sqlmock.NewResult(0, 0),
		)

	err = repo.Reactivate(
		context.Background(),
		999,
	)

	if !errors.Is(err, ErrUserNotFound) {
		t.Fatalf(
			"expected ErrUserNotFound got %v",
			err,
		)
	}
}

func TestSQLRepository_Reactivate_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("database failed")

	mock.ExpectExec(
		"UPDATE users[[:space:]]+SET[[:space:]]+account_status = 'active'",
	).
		WithArgs(
			sqlmock.AnyArg(),
			uint(10),
		).
		WillReturnError(expectedErr)

	err = repo.Reactivate(
		context.Background(),
		10,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected database error got %v",
			err,
		)
	}
}

func TestSQLRepository_ListForAdmin_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	filters := AdminUserFilters{
		Search:        "Rodrigue",
		Role:          "cleaner",
		AccountStatus: "active",
		Limit:         25,
		Offset:        10,
	}

	countPattern := `(?s)SELECT COUNT\(\*\).*FROM users.*WHERE 1 = 1.*LOWER\(full_name\) LIKE LOWER\(\$1\).*OR LOWER\(email\) LIKE LOWER\(\$1\).*LOWER\(role\) = LOWER\(\$2\).*LOWER\(account_status\) = LOWER\(\$3\)`

	mock.ExpectQuery(countPattern).
		WithArgs(
			"%Rodrigue%",
			"cleaner",
			"active",
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	rows := sqlmock.NewRows([]string{
		"id",
		"full_name",
		"email",
		"role",
		"account_status",
		"suspension_reason",
		"suspended_by",
		"suspended_at",
		"public_code",
		"created_at",
		"updated_at",
	}).AddRow(
		16,
		"Rodrigue Ghenda",
		"rodrigue@test.com",
		"cleaner",
		"active",
		"",
		nil,
		"",
		"JB-7KQ4M",
		"2026-09-22",
		"2026-09-22",
	)

	listPattern := `(?s)SELECT.*FROM users.*WHERE 1 = 1.*LOWER\(full_name\) LIKE LOWER\(\$1\).*OR LOWER\(email\) LIKE LOWER\(\$1\).*LOWER\(role\) = LOWER\(\$2\).*LOWER\(account_status\) = LOWER\(\$3\).*ORDER BY created_at DESC, id DESC.*LIMIT \$4.*OFFSET \$5`

	mock.ExpectQuery(listPattern).
		WithArgs(
			"%Rodrigue%",
			"cleaner",
			"active",
			25,
			10,
		).
		WillReturnRows(rows)

	users, total, err := repo.ListForAdmin(
		context.Background(),
		filters,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if total != 1 {
		t.Fatalf("expected total 1, got %d", total)
	}

	if len(users) != 1 {
		t.Fatalf("expected 1 user, got %d", len(users))
	}

	if users[0].ID != 16 {
		t.Fatalf("expected user ID 16, got %d", users[0].ID)
	}

	if users[0].FullName != "Rodrigue Ghenda" {
		t.Fatalf("unexpected full name %q", users[0].FullName)
	}

	if users[0].Role != "cleaner" {
		t.Fatalf("expected cleaner role, got %q", users[0].Role)
	}

	if users[0].AccountStatus != "active" {
		t.Fatalf(
			"expected active account status, got %q",
			users[0].AccountStatus,
		)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ListForAdmin_NoFilters(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM users.*WHERE 1 = 1`,
	).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(0),
		)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM users.*WHERE 1 = 1.*ORDER BY created_at DESC, id DESC.*LIMIT \$1.*OFFSET \$2`,
	).
		WithArgs(20, 0).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"id",
				"full_name",
				"email",
				"role",
				"account_status",
				"suspension_reason",
				"suspended_by",
				"suspended_at",
				"public_code",
				"created_at",
				"updated_at",
			}),
		)

	users, total, err := repo.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			Limit: 20,
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if total != 0 {
		t.Fatalf("expected total 0, got %d", total)
	}

	if users == nil {
		t.Fatal("expected empty user slice, got nil")
	}

	if len(users) != 0 {
		t.Fatalf("expected 0 users, got %d", len(users))
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ListForAdmin_CountError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("count failed")

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM users`,
	).
		WillReturnError(expectedErr)

	users, total, err := repo.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			Limit: 20,
		},
	)

	if users != nil {
		t.Fatalf("expected nil users, got %+v", users)
	}

	if total != 0 {
		t.Fatalf("expected total 0, got %d", total)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_ListForAdmin_QueryError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	expectedErr := errors.New("list failed")

	mock.ExpectQuery(
		`(?s)SELECT COUNT\(\*\).*FROM users`,
	).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	mock.ExpectQuery(
		`(?s)SELECT.*FROM users`,
	).
		WithArgs(20, 0).
		WillReturnError(expectedErr)

	users, total, err := repo.ListForAdmin(
		context.Background(),
		AdminUserFilters{
			Limit: 20,
		},
	)

	if users != nil {
		t.Fatalf("expected nil users, got %+v", users)
	}

	if total != 0 {
		t.Fatalf("expected total 0 after query error, got %d", total)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
