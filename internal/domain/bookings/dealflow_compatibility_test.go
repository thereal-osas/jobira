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
