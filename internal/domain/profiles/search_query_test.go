package profiles

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSQLRepository_Search_ByNameOrCode(t *testing.T) {
	repository, mock, cleanup := newProfilesRepositoryTest(t)
	defer cleanup()

	mock.ExpectQuery(`(?s)FROM users.*LOWER\(full_name\) LIKE.*LOWER\(public_code\) LIKE`).
		WithArgs("%JB-7KQ%").
		WillReturnRows(sqlmock.NewRows(append(profileColumns(), "full_name", "public_code")))

	if _, err := repository.Search(context.Background(), SearchProfilesRequest{Query: "JB-7KQ"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
