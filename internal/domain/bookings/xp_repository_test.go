package bookings

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCountRepeatClients_Success(t *testing.T) {
	tests := []struct {
		name  string
		count int
	}{
		{
			name:  "no repeat clients",
			count: 0,
		},
		{
			name:  "one repeat client",
			count: 1,
		},
		{
			name:  "multiple repeat clients",
			count: 3,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatalf("sqlmock setup failed: %v", err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectQuery(`SELECT COUNT\s*\(\s*\*\s*\)`).
				WithArgs(uint(42)).
				WillReturnRows(
					sqlmock.NewRows([]string{"count"}).
						AddRow(tt.count),
				)

			count, err := repo.CountRepeatClients(
				context.Background(),
				42,
			)

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if count != tt.count {
				t.Fatalf(
					"expected count %d, got %d",
					tt.count,
					count,
				)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet SQL expectations: %v", err)
			}
		})
	}
}

func TestCountRepeatClients_InvalidCleanerID(t *testing.T) {
	db, _, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock setup failed: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	_, err = repo.CountRepeatClients(
		context.Background(),
		0,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput, got %v",
			err,
		)
	}
}

func TestCountRepeatClients_DatabaseError(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock setup failed: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(`SELECT COUNT\s*\(\s*\*\s*\)`).
		WithArgs(uint(42)).
		WillReturnError(errors.New("database unavailable"))

	_, err = repo.CountRepeatClients(
		context.Background(),
		42,
	)

	if err == nil {
		t.Fatal("expected database error")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}

func TestCountRepeatClients_QueryIncludesEligibilityRules(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("sqlmock setup failed: %v", err)
	}
	defer db.Close()

	repo := NewSQLRepository(db)

	mock.ExpectQuery(
		`(?s)FROM bookings.*cleaner_id = \$1.*status = 'closed'.*closure_status = 'client_confirmed'.*client_confirmed_completion = true.*GROUP BY client_id.*HAVING COUNT\(\*\) >= 2`,
	).
		WithArgs(uint(42)).
		WillReturnRows(
			sqlmock.NewRows([]string{"count"}).AddRow(1),
		)

	count, err := repo.CountRepeatClients(
		context.Background(),
		42,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if count != 1 {
		t.Fatalf("expected one repeat client, got %d", count)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatalf("unmet SQL expectations: %v", err)
	}
}
