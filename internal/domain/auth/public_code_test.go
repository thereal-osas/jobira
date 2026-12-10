package auth

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_CreateUser_RetriesPublicCodeClash(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sql mock: %v", err)
	}
	defer db.Close()

	clash := errors.New(`pq: duplicate key value violates unique constraint "users_public_code_key"`)

	mock.ExpectQuery("INSERT INTO users").WillReturnError(clash)
	mock.ExpectQuery("INSERT INTO users").
		WillReturnRows(sqlmock.NewRows([]string{"id", "public_code"}).AddRow(uint(9), "JB-2HXP9"))

	user := &User{FullName: "Ada", Email: "ada@test.com", PasswordHash: "hash", Role: RoleCleaner}
	if err := NewSQLRepository(db).CreateUser(context.Background(), user); err != nil {
		t.Fatalf("expected the retry to succeed, got %v", err)
	}

	if user.ID != 9 || user.PublicCode != "JB-2HXP9" {
		t.Fatalf("unexpected user after retry: %+v", user)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSQLRepository_CreateUser_SecondPublicCodeClashIsNotEmailInUse(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to create sql mock: %v", err)
	}
	defer db.Close()

	clash := errors.New(`pq: duplicate key value violates unique constraint "users_public_code_key"`)

	mock.ExpectQuery("INSERT INTO users").WillReturnError(clash)
	mock.ExpectQuery("INSERT INTO users").WillReturnError(clash)

	err = NewSQLRepository(db).CreateUser(context.Background(), &User{FullName: "Ada", Email: "ada@test.com", Role: RoleCleaner})
	if err == nil || errors.Is(err, ErrEmailAlreadyInUse) {
		t.Fatalf("expected a plain error, got %v", err)
	}
}
