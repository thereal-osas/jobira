package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestTransactionalCommercialPropertyCapacity(t *testing.T) {
	cases := []struct {
		name    string
		family  string
		tier    string
		status  string
		purpose string
		count   int
		want    error
	}{
		{
			name:   "household_free_available",
			family: "household",
			count:  0,
		},
		{
			name:   "household_free_exhausted",
			family: "household",
			count:  1,
			want:   ErrPropertyLimitReached,
		},
		{
			name:   "household_standard_exhausted",
			family: "household",
			tier:   "standard",
			count:  1,
			want:   ErrPropertyLimitReached,
		},
		{
			name:   "household_premium_available",
			family: "household",
			tier:   "premium",
			count:  1,
		},
		{
			name:   "business_free_available",
			family: "business_client",
			count:  0,
		},
		{
			name:   "business_free_exhausted",
			family: "business_client",
			count:  1,
			want:   ErrPropertyLimitReached,
		},
		{
			name:   "business_standard_exhausted",
			family: "business_client",
			tier:   "standard",
			count:  5,
			want:   ErrPropertyLimitReached,
		},
		{
			name:   "business_premium_available",
			family: "business_client",
			tier:   "premium",
			count:  9,
		},
		{
			name:   "inactive_account_rejected",
			family: "household",
			status: "suspended",
			want:   ErrForbidden,
		},
		{
			name:    "household_rental_rejected",
			family:  "household",
			purpose: "rental_cleaning",
			want:    ErrForbidden,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()

			if err != nil {
				t.Fatal(err)
			}

			defer db.Close()

			ctx := context.Background()

			status := tc.status

			if status == "" {
				status = "active"
			}

			purpose := tc.purpose

			if purpose == "" {
				purpose = "personal_cleaning"

				if tc.family == "business_client" {
					purpose = "rental_cleaning"
				}
			}

			mock.ExpectBegin()

			mock.ExpectQuery(
				`SELECT role,.*FROM users.*FOR UPDATE`,
			).WithArgs(
				uint(10),
			).WillReturnRows(
				sqlmock.NewRows(
					[]string{
						"role",
						"account_family",
						"account_status",
					},
				).AddRow(
					"client",
					tc.family,
					status,
				),
			)

			if !errors.Is(tc.want, ErrForbidden) {
				query := mock.ExpectQuery(
					`SELECT sp.subscription_tier,.*FROM user_subscriptions.*sp\.role_type = 'client'.*FOR SHARE`,
				).WithArgs(
					uint(10),
					tc.family,
				)

				if tc.tier == "" {
					query.WillReturnError(sql.ErrNoRows)
					mock.ExpectQuery(`SELECT pas\.launch_grace_enabled`).WithArgs(uint(10), tc.family).WillReturnError(sql.ErrNoRows)
				} else {
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{
								"subscription_tier",
								"paid",
							},
						).AddRow(tc.tier, true),
					)
				}

				mock.ExpectQuery(
					`SELECT COUNT\(\*\).*FROM property_profiles.*is_active = TRUE`,
				).WithArgs(
					uint(10),
				).WillReturnRows(
					sqlmock.NewRows(
						[]string{"count"},
					).AddRow(tc.count),
				)
			}

			mock.ExpectRollback()

			tx, err := db.BeginTx(ctx, nil)

			if err != nil {
				t.Fatal(err)
			}

			property := &Property{
				OwnerUserID:     10,
				PropertyType:    "house",
				PropertyPurpose: purpose,
			}

			err = enforceTransactionalPropertyCapacity(
				ctx,
				tx,
				property,
			)

			if !errors.Is(err, tc.want) {
				t.Errorf(
					"expected %v, got %v",
					tc.want,
					err,
				)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}

			if errors.Is(tc.want, ErrPropertyLimitReached) {
				recorder := httptest.NewRecorder()

				writePropertyError(
					recorder,
					ErrPropertyLimitReached,
				)

				if recorder.Code != http.StatusConflict {
					t.Fatalf(
						"expected HTTP 409, got %d",
						recorder.Code,
					)
				}
			}
		})
	}
}
