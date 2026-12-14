package repeatbookings

import (
	"regexp"

	"github.com/DATA-DOG/go-sqlmock"
)

func expectRepeatSecurity(
	mock sqlmock.Sqlmock,
	propertyID *uint,
	companyID *uint,
	applicationID *uint,
) {
	for _, id := range []uint{5, 8} {
		mock.ExpectQuery(
			regexp.QuoteMeta(
				"SELECT id FROM users WHERE id = $1 AND account_status = 'active' FOR SHARE",
			),
		).WithArgs(id).WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(id),
		)
	}

	if companyID != nil {
		mock.ExpectQuery(
			regexp.QuoteMeta(
				"SELECT owner_id FROM companies WHERE id = $1 FOR SHARE",
			),
		).WithArgs(*companyID).WillReturnRows(
			sqlmock.NewRows([]string{"owner_id"}).AddRow(5),
		)

		mock.ExpectQuery(
			regexp.QuoteMeta(
				"SELECT role, status FROM company_members WHERE company_id = $1 AND user_id = $2 FOR SHARE",
			),
		).WithArgs(*companyID, uint(5)).WillReturnRows(
			sqlmock.NewRows(
				[]string{"role", "status"},
			).AddRow("owner", "active"),
		)
	}

	if propertyID != nil {
		mock.ExpectQuery(
			regexp.QuoteMeta(
				"SELECT owner_user_id, company_id, is_active FROM property_profiles WHERE id = $1 FOR SHARE",
			),
		).WithArgs(*propertyID).WillReturnRows(
			sqlmock.NewRows(
				[]string{"owner_user_id", "company_id", "is_active"},
			).AddRow(5, companyID, true),
		)
	}

	mock.ExpectQuery(
		regexp.QuoteMeta(
			"SELECT id FROM jobs WHERE id = $1 FOR KEY SHARE",
		),
	).WithArgs(uint(7)).WillReturnRows(
		sqlmock.NewRows([]string{"id"}).AddRow(7),
	)

	mock.ExpectQuery(
		regexp.QuoteMeta(`
            SELECT
                client_id,
                cleaner_id,
                job_id,
                property_id,
                hiring_company_id,
                application_id,
                status
            FROM bookings
            WHERE id = $1
            FOR SHARE
        `),
	).WithArgs(uint(10)).WillReturnRows(
		sqlmock.NewRows([]string{
			"client_id",
			"cleaner_id",
			"job_id",
			"property_id",
			"hiring_company_id",
			"application_id",
			"status",
		}).AddRow(
			5, 8, 7,
			propertyID,
			companyID,
			applicationID,
			"completed",
		),
	)

	mock.ExpectQuery(
		regexp.QuoteMeta(`
            SELECT id
            FROM users
            WHERE id = $1
              AND account_status = 'active'
            FOR SHARE
        `),
	).WithArgs(uint(5)).WillReturnRows(
		sqlmock.NewRows([]string{"id"}).AddRow(5),
	)

	mock.ExpectQuery(
		`SELECT sp\.id FROM user_subscriptions us`,
	).WithArgs(uint(5)).WillReturnRows(
		sqlmock.NewRows([]string{"id"}).AddRow(1),
	)
}
