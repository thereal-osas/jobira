package bookings

import (
	"regexp"

	"github.com/DATA-DOG/go-sqlmock"
)

func expectDealFlowJobLock(mock sqlmock.Sqlmock, booking *Booking) {
	mock.ExpectExec(regexp.QuoteMeta(`
        SELECT pg_advisory_xact_lock(
            hashtextextended('jobira:dealflow:job:' || $1::text, 0)
        )
    `)).
		WithArgs(booking.JobID).
		WillReturnResult(sqlmock.NewResult(0, 1))
}

func expectNoDealFlowAgreement(mock sqlmock.Sqlmock, booking *Booking) {
	mock.ExpectQuery(regexp.QuoteMeta(`
        SELECT client_id
        FROM jobs
        WHERE id = $1
        FOR SHARE
    `)).
		WithArgs(booking.JobID).
		WillReturnRows(
			sqlmock.NewRows([]string{"client_id"}).
				AddRow(booking.ClientID),
		)

	if booking.ApplicationID != nil {
		mock.ExpectQuery(regexp.QuoteMeta(`
            SELECT id
            FROM applications
            WHERE id = $1
              AND job_id = $2
              AND cleaner_id = $3
            FOR SHARE
        `)).
			WithArgs(
				*booking.ApplicationID,
				booking.JobID,
				booking.CleanerID,
			).
			WillReturnRows(
				sqlmock.NewRows([]string{"id"}).
					AddRow(*booking.ApplicationID),
			)

		mock.ExpectQuery(regexp.QuoteMeta(`
            SELECT
                a.talent_pool_entry_id,
                j.company_id,
                j.client_id,
                a.cleaner_id
            FROM applications a
            JOIN jobs j ON j.id = a.job_id
            WHERE a.id = $1
            FOR SHARE OF a,j
        `)).
			WithArgs(*booking.ApplicationID).
			WillReturnRows(
				sqlmock.NewRows([]string{
					"talent_pool_entry_id",
					"company_id",
					"client_id",
					"cleaner_id",
				}).AddRow(
					nil,
					booking.HiringCompanyID,
					booking.ClientID,
					booking.CleanerID,
				),
			)
	}

	mock.ExpectQuery(regexp.QuoteMeta(`
        SELECT id
        FROM applications
        WHERE job_id = $1
          AND cleaner_id = $2
          AND talent_pool_entry_id IS NOT NULL
        ORDER BY id
        LIMIT 1
        FOR SHARE
    `)).
		WithArgs(booking.JobID, booking.CleanerID).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	mock.ExpectQuery(regexp.QuoteMeta(`
        SELECT id
        FROM job_invitations
        WHERE job_id = $1
          AND cleaner_id = $2
          AND talent_pool_entry_id IS NOT NULL
        ORDER BY id
        LIMIT 1
        FOR SHARE
    `)).
		WithArgs(booking.JobID, booking.CleanerID).
		WillReturnRows(sqlmock.NewRows([]string{"id"}))

	mock.ExpectQuery(regexp.QuoteMeta(`
        SELECT n.id,
               n.application_id,
               n.status,
               n.booking_id
        FROM dealflow_negotiations n
        JOIN applications a
          ON a.id = n.application_id
        JOIN jobs j
          ON j.id = a.job_id
        WHERE a.job_id = $1
          AND a.cleaner_id = $2
          AND j.client_id = $3
        FOR UPDATE OF n
    `)).
		WithArgs(
			booking.JobID,
			booking.CleanerID,
			booking.ClientID,
		).
		WillReturnRows(sqlmock.NewRows(
			[]string{"id", "application_id", "status", "booking_id"},
		))
}
