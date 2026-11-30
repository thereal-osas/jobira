package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCheckoutPlanAvailabilitySecurity(t *testing.T) {
	cases := []struct {
		name            string
		unavailable     bool
		databaseFailure bool
	}{
		{name: "active_plan"},
		{name: "disabled_plan", unavailable: true},
		{name: "unknown_plan", unavailable: true},
		{name: "database_failure", databaseFailure: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			query := mock.ExpectQuery(
				`(?s)SELECT\s+id,.*FROM subscription_plans\s+WHERE id = \$1\s+AND is_active = true\s+LIMIT 1`,
			).WithArgs(uint(10))

			dbFailure := errors.New("database unavailable")

			switch {
			case tc.unavailable:
				query.WillReturnError(sql.ErrNoRows)
			case tc.databaseFailure:
				query.WillReturnError(dbFailure)
			default:
				query.WillReturnRows(
					sqlmock.NewRows([]string{
						"id",
						"name",
						"role_type",
						"price_pence",
						"stripe_price_id",
					}).AddRow(
						10,
						"Active cleaner plan",
						"cleaner",
						1500,
						"price_test_active",
					),
				)
			}

			plan, err := repo.GetPlanByID(
				context.Background(), 10,
			)

			switch {
			case tc.unavailable:
				if !errors.Is(err, ErrPlanNotFound) || plan != nil {
					t.Fatalf("unavailable plan returned: %v, %v", plan, err)
				}
			case tc.databaseFailure:
				if !errors.Is(err, dbFailure) || plan != nil {
					t.Fatalf("database failure not preserved: %v, %v", plan, err)
				}
			default:
				if err != nil || plan == nil {
					t.Fatalf("active plan rejected: %v", err)
				}
				if plan.ID != 10 ||
					plan.PricePence != 1500 ||
					plan.StripePriceID != "price_test_active" {
					t.Fatalf("unexpected plan: %+v", plan)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
