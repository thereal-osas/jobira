package applications

import "github.com/DATA-DOG/go-sqlmock"

func expectAtomicLifetimeAllowance(mock sqlmock.Sqlmock) {
	mock.ExpectExec(`INSERT INTO user_usage`).
		WithArgs(20, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectExec(`INSERT INTO user_daily_access`).
		WithArgs(20, sqlmock.AnyArg()).
		WillReturnResult(sqlmock.NewResult(0, 1))

	mock.ExpectQuery(`SELECT uu.user_id,.*FROM user_usage uu`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"user_id",
				"subscription_status",
				"paid_access_eligible",
				"paid_application_limit",
				"trial_active",
				"application_count",
				"free_application_limit",
				"free_applications_used",
				"applications_today",
				"daily_application_limit",
				"free_job_visibility_delay_minutes",
			}).AddRow(
				20, "inactive", false, 0, false,
				0, 5, 0, 0, 5, 20,
			),
		)

	mock.ExpectQuery(`SELECT u.role,.*FROM users u CROSS JOIN LATERAL`).
		WithArgs(20).
		WillReturnRows(
			sqlmock.NewRows([]string{
				"role",
				"account_family",
				"account_status",
				"launch_grace_enabled",
				"launch_grace_started_at",
				"current_time",
				"standard_available",
				"paid",
			}),
		)
}
