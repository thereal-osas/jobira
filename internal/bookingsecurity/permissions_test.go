package bookingsecurity

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestLockPermissions(t *testing.T) {
	companyID := uint(25)
	propertyID := uint(40)
	zeroID := uint(0)

	databaseErr := errors.New("database unavailable")

	tests := []struct {
		name            string
		clientID        uint
		company         *uint
		property        *uint
		companyOwner    uint
		companyErr      error
		role            string
		status          string
		membershipErr   error
		propertyOwner   uint
		propertyCompany interface{}
		propertyActive  bool
		propertyErr     error
		wantErr         error
	}{
		{
			name:     "legacy_personal_booking",
			clientID: 5,
		},
		{
			name:    "invalid_client",
			wantErr: ErrForbidden,
		},
		{
			name:     "invalid_company_id",
			clientID: 5,
			company:  &zeroID,
			wantErr:  ErrForbidden,
		},
		{
			name:     "invalid_property_id",
			clientID: 5,
			property: &zeroID,
			wantErr:  ErrForbidden,
		},
		{
			name:         "active_company_owner",
			clientID:     5,
			company:      &companyID,
			companyOwner: 5,
			role:         "owner",
			status:       "active",
		},
		{
			name:         "active_company_admin",
			clientID:     5,
			company:      &companyID,
			companyOwner: 99,
			role:         "admin",
			status:       "active",
		},
		{
			name:       "company_deleted",
			clientID:   5,
			company:    &companyID,
			companyErr: sql.ErrNoRows,
			wantErr:    ErrForbidden,
		},
		{
			name:       "company_database_failure",
			clientID:   5,
			company:    &companyID,
			companyErr: databaseErr,
			wantErr:    databaseErr,
		},
		{
			name:          "membership_removed",
			clientID:      5,
			company:       &companyID,
			companyOwner:  5,
			membershipErr: sql.ErrNoRows,
			wantErr:       ErrForbidden,
		},
		{
			name:          "membership_database_failure",
			clientID:      5,
			company:       &companyID,
			companyOwner:  5,
			membershipErr: databaseErr,
			wantErr:       databaseErr,
		},
		{
			name:         "inactive_owner",
			clientID:     5,
			company:      &companyID,
			companyOwner: 5,
			role:         "owner",
			status:       "inactive",
			wantErr:      ErrForbidden,
		},
		{
			name:         "suspended_admin",
			clientID:     5,
			company:      &companyID,
			companyOwner: 99,
			role:         "admin",
			status:       "suspended",
			wantErr:      ErrForbidden,
		},
		{
			name:         "demoted_admin",
			clientID:     5,
			company:      &companyID,
			companyOwner: 99,
			role:         "cleaner",
			status:       "active",
			wantErr:      ErrForbidden,
		},
		{
			name:         "unknown_membership_role",
			clientID:     5,
			company:      &companyID,
			companyOwner: 5,
			role:         "unknown",
			status:       "active",
			wantErr:      ErrForbidden,
		},
		{
			name:         "unknown_membership_status",
			clientID:     5,
			company:      &companyID,
			companyOwner: 5,
			role:         "owner",
			status:       "unknown",
			wantErr:      ErrForbidden,
		},
		{
			name:           "active_personal_property",
			clientID:       5,
			property:       &propertyID,
			propertyOwner:  5,
			propertyActive: true,
		},
		{
			name:           "foreign_personal_property",
			clientID:       5,
			property:       &propertyID,
			propertyOwner:  99,
			propertyActive: true,
			wantErr:        ErrForbidden,
		},
		{
			name:          "inactive_property",
			clientID:      5,
			property:      &propertyID,
			propertyOwner: 5,
			wantErr:       ErrForbidden,
		},
		{
			name:        "deleted_property",
			clientID:    5,
			property:    &propertyID,
			propertyErr: sql.ErrNoRows,
			wantErr:     ErrForbidden,
		},
		{
			name:        "property_database_failure",
			clientID:    5,
			property:    &propertyID,
			propertyErr: databaseErr,
			wantErr:     databaseErr,
		},
		{
			name:            "company_property_on_personal_booking",
			clientID:        5,
			property:        &propertyID,
			propertyOwner:   5,
			propertyCompany: int64(25),
			propertyActive:  true,
			wantErr:         ErrForbidden,
		},
		{
			name:            "authorized_company_property",
			clientID:        5,
			company:         &companyID,
			property:        &propertyID,
			companyOwner:    5,
			role:            "owner",
			status:          "active",
			propertyOwner:   5,
			propertyCompany: int64(25),
			propertyActive:  true,
		},
		{
			name:            "admin_without_company_property_ownership",
			clientID:        5,
			company:         &companyID,
			property:        &propertyID,
			companyOwner:    99,
			role:            "admin",
			status:          "active",
			propertyOwner:   99,
			propertyCompany: int64(25),
			propertyActive:  true,
			wantErr:         ErrForbidden,
		},
		{
			name:            "cross_company_property",
			clientID:        5,
			company:         &companyID,
			property:        &propertyID,
			companyOwner:    5,
			role:            "owner",
			status:          "active",
			propertyOwner:   5,
			propertyCompany: int64(99),
			propertyActive:  true,
			wantErr:         ErrForbidden,
		},
		{
			name:           "personal_property_on_company_booking",
			clientID:       5,
			company:        &companyID,
			property:       &propertyID,
			companyOwner:   5,
			role:           "owner",
			status:         "active",
			propertyOwner:  5,
			propertyActive: true,
			wantErr:        ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			valid := tt.clientID != 0 &&
				(tt.company == nil || *tt.company != 0) &&
				(tt.property == nil || *tt.property != 0)

			proceed := valid

			if proceed && tt.company != nil {
				query := mock.ExpectQuery(
					`SELECT owner_id\s+FROM companies\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(*tt.company)

				if tt.companyErr != nil {
					query.WillReturnError(tt.companyErr)
					proceed = false
				} else {
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{"owner_id"},
						).AddRow(tt.companyOwner),
					)
				}

				if proceed {
					membership := mock.ExpectQuery(
						`SELECT role, status\s+FROM company_members\s+WHERE company_id = \$1\s+AND user_id = \$2\s+FOR SHARE`,
					).WithArgs(
						*tt.company,
						tt.clientID,
					)

					if tt.membershipErr != nil {
						membership.WillReturnError(
							tt.membershipErr,
						)
						proceed = false
					} else {
						membership.WillReturnRows(
							sqlmock.NewRows(
								[]string{"role", "status"},
							).AddRow(
								tt.role,
								tt.status,
							),
						)

						proceed = tt.status == "active" &&
							(tt.role == "owner" ||
								tt.role == "admin")
					}
				}
			}

			if proceed && tt.property != nil {
				query := mock.ExpectQuery(
					`SELECT owner_user_id,\s+company_id,\s+is_active\s+FROM property_profiles\s+WHERE id = \$1\s+FOR SHARE`,
				).WithArgs(*tt.property)

				if tt.propertyErr != nil {
					query.WillReturnError(tt.propertyErr)
				} else {
					query.WillReturnRows(
						sqlmock.NewRows(
							[]string{
								"owner_user_id",
								"company_id",
								"is_active",
							},
						).AddRow(
							tt.propertyOwner,
							tt.propertyCompany,
							tt.propertyActive,
						),
					)
				}
			}

			mock.ExpectRollback()

			tx, err := db.BeginTx(
				context.Background(),
				nil,
			)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			err = LockPermissions(
				context.Background(),
				tx,
				tt.clientID,
				tt.company,
				tt.property,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
