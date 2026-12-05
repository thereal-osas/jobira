package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestCompanySeatCatalogueRepository(t *testing.T) {
	cases := []struct {
		name          string
		priceID       string
		family        string
		tier          string
		interval      string
		amount        int
		currency      string
		active        bool
		rowCount      int
		databaseError bool
		expectedError error
	}{
		{
			"MonthlyStandard",
			"price_base_monthly",
			"company", "standard", "monthly",
			299, "gbp", true, 1, false, nil,
		},
		{
			"AnnualPremium",
			"price_base_annual",
			"company", "premium", "annual",
			2990, "gbp", true, 1, false, nil,
		},
		{
			"InactiveSeatPrice",
			"price_base_monthly",
			"company", "standard", "monthly",
			299, "gbp", false, 1, false, nil,
		},
		{
			"SoloWithoutSeatPrice",
			"price_solo",
			"solo", "standard", "monthly",
			0, "", false, 1, false, nil,
		},
		{
			"LegacyCompanyWithoutSeatPrice",
			"price_legacy",
			"company", "legacy", "monthly",
			0, "", false, 1, false, nil,
		},
		{
			"UnknownOrInactiveBasePrice",
			"price_unknown",
			"", "", "",
			0, "", false, 0, false,
			ErrPlanNotFound,
		},
		{
			"DuplicateBaseMapping",
			"price_duplicate",
			"company", "standard", "monthly",
			299, "gbp", true, 2, false,
			ErrInvalidCompanySeatItems,
		},
		{
			"BlankPrice",
			"",
			"", "", "",
			0, "", false, 0, false,
			ErrInvalidInput,
		},
		{
			"WhitespacePrice",
			"   ",
			"", "", "",
			0, "", false, 0, false,
			ErrInvalidInput,
		},
		{
			"DatabaseFailure",
			"price_base_monthly",
			"", "", "",
			0, "", false, 0, true, nil,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()

			repo := &SQLRepository{db: db}

			dbError := errors.New("catalogue unavailable")

			if tc.priceID != "" && tc.priceID != "   " {
				expectation := mock.ExpectQuery(
					`(?s)SELECT sp\.id, sp\.plan_type, sp\.subscription_tier, sp\.billing_interval, sp\.stripe_price_id, .*LEFT JOIN company_seat_prices csp ON csp\.billing_interval = sp\.billing_interval AND sp\.plan_type = 'company' AND sp\.subscription_tier IN .*WHERE sp\.stripe_price_id = \$1 AND sp\.is_active = true`,
				).WithArgs(tc.priceID)

				if tc.databaseError {
					expectation.WillReturnError(dbError)
				} else {
					rows := sqlmock.NewRows([]string{
						"id",
						"plan_type",
						"subscription_tier",
						"billing_interval",
						"stripe_price_id",
						"seat_price_id",
						"amount_pence",
						"currency",
						"is_active",
					})

					seatPriceID := ""

					if tc.amount > 0 {
						seatPriceID = "price_additional_seat"
					}

					for i := 0; i < tc.rowCount; i++ {
						rows.AddRow(
							10+i,
							tc.family,
							tc.tier,
							tc.interval,
							tc.priceID,
							seatPriceID,
							tc.amount,
							tc.currency,
							tc.active,
						)
					}

					expectation.WillReturnRows(rows)
				}
			}

			lookup, err := companySeatCatalogueLookup(repo)
			if err != nil {
				t.Fatal(err)
			}

			result, err := lookup(
				context.Background(),
				tc.priceID,
			)

			expectedError := tc.expectedError

			if tc.databaseError {
				expectedError = dbError
			}

			if expectedError != nil {
				if !errors.Is(err, expectedError) ||
					result != nil {
					t.Fatalf(
						"expected error=%v, got result=%+v error=%v",
						expectedError, result, err,
					)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}

				if result == nil ||
					result.PlanID != 10 ||
					result.BasePriceID != tc.priceID ||
					result.Family != tc.family ||
					result.Tier != tc.tier ||
					result.Interval != tc.interval ||
					result.SeatAmountPence != tc.amount ||
					result.SeatCurrency != tc.currency ||
					result.SeatPriceActive != tc.active {
					t.Fatalf(
						"incorrect catalogue result: %+v",
						result,
					)
				}
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
