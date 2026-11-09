package reputation

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestAwardXP_Success(t *testing.T) {
	repo, mock, cleanup := newMockRepository(t)
	defer cleanup()

	mock.ExpectBegin()

	mock.ExpectQuery(regexp.QuoteMeta(
		"INSERT INTO xp_ledger",
	)).
		WithArgs(
			XPActorCleaner,
			uint(15),
			XPProfileCompleted,
			"profile:15",
			15,
		).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(1),
		)

	mock.ExpectExec(regexp.QuoteMeta(
		"INSERT INTO xp_balances",
	)).
		WithArgs(XPActorCleaner, uint(15), 15).
		WillReturnResult(sqlmock.NewResult(1, 1))

	mock.ExpectCommit()

	awarded, err := repo.AwardXP(
		context.Background(),
		XPActorCleaner,
		15,
		XPProfileCompleted,
		"profile:15",
	)
	if err != nil {
		t.Fatal(err)
	}
	if !awarded {
		t.Fatal("expected XP to be awarded")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAwardXP_Duplicate(t *testing.T) {
	repo, mock, cleanup := newMockRepository(t)
	defer cleanup()

	mock.ExpectBegin()

	mock.ExpectQuery("INSERT INTO xp_ledger").
		WithArgs(
			XPActorCleaner,
			uint(15),
			XPProfileCompleted,
			"profile:15",
			15,
		).
		WillReturnError(sql.ErrNoRows)

	mock.ExpectRollback()

	awarded, err := repo.AwardXP(
		context.Background(),
		XPActorCleaner,
		15,
		XPProfileCompleted,
		"profile:15",
	)
	if err != nil {
		t.Fatal(err)
	}
	if awarded {
		t.Fatal("duplicate XP must not be awarded")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestAwardXP_InvalidEvent(t *testing.T) {
	repo, _, cleanup := newMockRepository(t)
	defer cleanup()

	_, err := repo.AwardXP(
		context.Background(),
		XPActorCleaner,
		15,
		XPEvent("invalid_event"),
		"profile:15",
	)

	if !errors.Is(err, ErrInvalidXPEvent) {
		t.Fatalf("expected ErrInvalidXPEvent, got %v", err)
	}
}

func TestGetXPBalance_Existing(t *testing.T) {
	repo, mock, cleanup := newMockRepository(t)
	defer cleanup()

	mock.ExpectQuery("SELECT total_xp").
		WithArgs(XPActorCleaner, uint(15)).
		WillReturnRows(
			sqlmock.NewRows([]string{"total_xp"}).AddRow(135),
		)

	balance, err := repo.GetXPBalance(
		context.Background(),
		XPActorCleaner,
		15,
	)
	if err != nil {
		t.Fatal(err)
	}

	if balance.TotalXP != 135 {
		t.Fatalf("expected 135 XP, got %d", balance.TotalXP)
	}

	if balance.Stage.Name != "Silver" {
		t.Fatalf("expected Silver, got %s", balance.Stage.Name)
	}
}

func TestGetXPBalance_NewStarter(t *testing.T) {
	repo, mock, cleanup := newMockRepository(t)
	defer cleanup()

	mock.ExpectQuery("SELECT total_xp").
		WithArgs(XPActorCleaner, uint(15)).
		WillReturnError(sql.ErrNoRows)

	balance, err := repo.GetXPBalance(
		context.Background(),
		XPActorCleaner,
		15,
	)
	if err != nil {
		t.Fatal(err)
	}

	if balance.TotalXP != 0 {
		t.Fatalf("expected 0 XP, got %d", balance.TotalXP)
	}

	if balance.Stage.Name != "New Starter" {
		t.Fatalf(
			"expected New Starter, got %s",
			balance.Stage.Name,
		)
	}
}
