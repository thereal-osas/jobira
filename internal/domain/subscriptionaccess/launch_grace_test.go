package subscriptionaccess

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_IsLaunchGraceActive_NoSettingsRow(t *testing.T) {
	db, mock := newSubscriptionAccessTestDB(t)

	repo := NewSQLRepository(db)

	mock.ExpectQuery("SELECT").WillReturnRows(sqlmock.NewRows([]string{"active"}))

	active, err := repo.IsLaunchGraceActive(context.Background())
	if err != nil {
		t.Fatalf("expected no error when no settings row exists, got %v", err)
	}

	if active {
		t.Fatal("expected launch grace to be inactive")
	}
}
