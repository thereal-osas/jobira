package billing

import (
	"context"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestParseStripePriceIDs_Success(t *testing.T) {
	prices, err := ParseStripePriceIDs(
		" household:monthly=price_1 , small_team:annual=price_2,",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(prices) != 2 {
		t.Fatalf("expected 2 prices, got %d", len(prices))
	}

	if prices[PriceKey{"household", "monthly"}] != "price_1" {
		t.Fatalf("unexpected household price %q", prices[PriceKey{"household", "monthly"}])
	}

	if prices[PriceKey{"small_team", "annual"}] != "price_2" {
		t.Fatalf("unexpected small team price %q", prices[PriceKey{"small_team", "annual"}])
	}
}

func TestParseStripePriceIDs_Invalid(t *testing.T) {
	tests := map[string]string{
		"empty":         "",
		"missing price": "solo:monthly=",
		"missing colon": "solo=price_1",
		"bad prefix":    "solo:monthly=prod_1",
		"no equals":     "solo:monthly",
		"duplicate":     "solo:monthly=price_1,solo:monthly=price_2",
	}

	for name, raw := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseStripePriceIDs(raw); err == nil {
				t.Fatalf("expected error for %q", raw)
			}
		})
	}
}

func TestSyncStripePriceIDs_Success(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(`(?s)UPDATE subscription_plans.*plan_type = \$2.*billing_interval = \$3.*is_active = true`).
		WithArgs("price_1", "household", "monthly").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectExec(`(?s)UPDATE subscription_plans`).
		WithArgs("price_2", "solo", "annual").
		WillReturnResult(sqlmock.NewResult(0, 1))
	mock.ExpectCommit()

	total, err := SyncStripePriceIDs(
		context.Background(),
		db,
		map[PriceKey]string{
			{"solo", "annual"}:       "price_2",
			{"household", "monthly"}: "price_1",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if total != 2 {
		t.Fatalf("expected 2 plans updated, got %d", total)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestSyncStripePriceIDs_UnknownPlanRollsBack(t *testing.T) {
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	mock.ExpectBegin()
	mock.ExpectExec(`(?s)UPDATE subscription_plans`).
		WithArgs("price_1", "gold", "monthly").
		WillReturnResult(sqlmock.NewResult(0, 0))
	mock.ExpectRollback()

	_, err = SyncStripePriceIDs(
		context.Background(),
		db,
		map[PriceKey]string{{"gold", "monthly"}: "price_1"},
	)
	if err == nil {
		t.Fatal("expected error for unknown plan")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
