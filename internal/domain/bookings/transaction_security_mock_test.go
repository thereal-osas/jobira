package bookings

import (
	"github.com/DATA-DOG/go-sqlmock"
)

func expectOrdinaryBookingSecurity(
	mock sqlmock.Sqlmock,
	booking *Booking,
) {
	mock.ExpectBegin()
	expectDealFlowJobLock(mock, booking)
	expectBookingSecurityLocks(mock, booking)
}

func expectBookingSecurityLocks(
	mock sqlmock.Sqlmock,
	booking *Booking,
) {

	first := booking.ClientID
	second := booking.CleanerID

	if first > second {
		first, second = second, first
	}

	mock.ExpectQuery(
		`SELECT id\s+FROM users\s+WHERE id = \$1\s+AND account_status = 'active'\s+FOR SHARE`,
	).WithArgs(first).
		WillReturnRows(
			sqlmock.NewRows([]string{"id"}).AddRow(first),
		)

	if second != first {
		mock.ExpectQuery(
			`SELECT id\s+FROM users\s+WHERE id = \$1\s+AND account_status = 'active'\s+FOR SHARE`,
		).WithArgs(second).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).AddRow(second),
			)
	}

	if booking.HiringCompanyID != nil {
		mock.ExpectQuery(
			`SELECT owner_id\s+FROM companies\s+WHERE id = \$1\s+FOR SHARE`,
		).WithArgs(*booking.HiringCompanyID).
			WillReturnRows(
				sqlmock.NewRows(
					[]string{"owner_id"},
				).AddRow(booking.ClientID),
			)

		mock.ExpectQuery(
			`SELECT role, status\s+FROM company_members\s+WHERE company_id = \$1\s+AND user_id = \$2\s+FOR SHARE`,
		).WithArgs(
			*booking.HiringCompanyID,
			booking.ClientID,
		).WillReturnRows(
			sqlmock.NewRows(
				[]string{"role", "status"},
			).AddRow("owner", "active"),
		)
	}

	if booking.PropertyID != nil {
		mock.ExpectQuery(
			`SELECT owner_user_id,\s+company_id,\s+is_active\s+FROM property_profiles\s+WHERE id = \$1\s+FOR SHARE`,
		).WithArgs(*booking.PropertyID).
			WillReturnRows(
				sqlmock.NewRows(
					[]string{
						"owner_user_id",
						"company_id",
						"is_active",
					},
				).AddRow(
					booking.ClientID,
					booking.HiringCompanyID,
					true,
				),
			)
	}

	mock.ExpectQuery(
		`SELECT client_id, company_id, property_id\s+FROM jobs\s+WHERE id = \$1\s+FOR SHARE`,
	).WithArgs(booking.JobID).
		WillReturnRows(
			sqlmock.NewRows(
				[]string{
					"client_id",
					"company_id",
					"property_id",
				},
			).AddRow(
				booking.ClientID,
				booking.HiringCompanyID,
				booking.PropertyID,
			),
		)
}
