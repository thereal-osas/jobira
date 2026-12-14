package bookings

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_RecurringPropertyPersistence(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")

	if dsn == "" {
		t.Fatal("JOBIRA_TEST_DATABASE_URL is required")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		90*time.Second,
	)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_ = adminDB.Close()
	})

	var databaseName string

	if err := adminDB.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}

	propertyID := uint(50)
	companyID := uint(40)
	applicationID := uint(60)
	invalidPropertyID := uint(999)

	tests := []struct {
		name         string
		property     *uint
		company      *uint
		rejectSecond bool
		wantSQLState string
	}{
		{
			name:     "personal_property",
			property: &propertyID,
		},
		{
			name:     "company_property",
			property: &propertyID,
			company:  &companyID,
		},
		{
			name: "legacy_personal",
		},
		{
			name:    "legacy_company",
			company: &companyID,
		},
		{
			name:         "invalid_property_forbidden",
			property:     &invalidPropertyID,
			wantSQLState: "forbidden",
		},
		{
			name:         "second_occurrence_failure",
			property:     &propertyID,
			company:      &companyID,
			rejectSecond: true,
			wantSQLState: "23514",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			schema := fmt.Sprintf(
				"recurring_property_%d",
				time.Now().UnixNano(),
			)

			if _, err := adminDB.ExecContext(
				ctx,
				"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
			); err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() {
				cleanupCtx, cleanupCancel := context.WithTimeout(
					context.Background(),
					10*time.Second,
				)
				defer cleanupCancel()

				if _, err := adminDB.ExecContext(
					cleanupCtx,
					"DROP SCHEMA IF EXISTS "+
						pq.QuoteIdentifier(schema)+" CASCADE",
				); err != nil {
					t.Errorf("schema cleanup failed: %v", err)
				}
			})

			testDSN, err := pq.ParseURL(dsn)
			if err != nil {
				testDSN = dsn
			}

			testDSN += " search_path=" + schema

			db, err := sql.Open("postgres", testDSN)
			if err != nil {
				t.Fatal(err)
			}

			t.Cleanup(func() {
				_ = db.Close()
			})

			_, err = db.ExecContext(ctx, `
CREATE TABLE users (
    id BIGINT PRIMARY KEY,
    account_status TEXT NOT NULL DEFAULT 'active',
    role TEXT NOT NULL DEFAULT 'client',
    account_family TEXT NOT NULL DEFAULT 'household'
);

CREATE TABLE subscription_plans (
    id BIGINT PRIMARY KEY,
    role_type TEXT NOT NULL,
    plan_type TEXT NOT NULL,
    subscription_tier TEXT NOT NULL,
    posting_included BOOLEAN NOT NULL,
    job_post_limit INTEGER NOT NULL,
    billing_interval TEXT NOT NULL DEFAULT 'monthly',
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE user_subscriptions (
    id BIGSERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL REFERENCES users(id),
    plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),
    status TEXT NOT NULL,
    current_period_end TIMESTAMP,
    cancel_at TIMESTAMP
);

INSERT INTO subscription_plans (
    id, role_type, plan_type, subscription_tier,
    posting_included, job_post_limit
) VALUES (
    1, 'client', 'household', 'standard', TRUE, 999
);

CREATE TABLE companies (
    id BIGINT PRIMARY KEY,
    owner_id BIGINT NOT NULL REFERENCES users(id)
);

CREATE TABLE company_members (
    company_id BIGINT NOT NULL REFERENCES companies(id),
    user_id BIGINT NOT NULL REFERENCES users(id),
    role TEXT NOT NULL,
    status TEXT NOT NULL,
    PRIMARY KEY (company_id, user_id)
);

CREATE TABLE property_profiles (
    id BIGINT PRIMARY KEY,
    owner_user_id BIGINT NOT NULL REFERENCES users(id),
    company_id BIGINT REFERENCES companies(id),
    is_active BOOLEAN NOT NULL DEFAULT TRUE
);

CREATE TABLE jobs (
    id BIGINT PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    company_id BIGINT REFERENCES companies(id),
    property_id BIGINT REFERENCES property_profiles(id)
);

CREATE TABLE applications (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);
CREATE TABLE dealflow_negotiations (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL UNIQUE
        REFERENCES applications(id),
    status TEXT NOT NULL,
    booking_id BIGINT NULL
);


CREATE TABLE job_invitations (
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);

CREATE TABLE booking_recurring_series (
    id BIGSERIAL PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    job_id BIGINT NOT NULL REFERENCES jobs(id),
    property_id BIGINT REFERENCES property_profiles(id)
        ON DELETE SET NULL,
    application_id BIGINT REFERENCES applications(id),
    frequency VARCHAR(20) NOT NULL,
    timezone VARCHAR(100) NOT NULL,
    local_start_time TIME NOT NULL,
    duration_minutes INTEGER NOT NULL,
    starts_on DATE NOT NULL,
    ends_on DATE NOT NULL,
    status VARCHAR(20) NOT NULL DEFAULT 'active',
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE bookings (
    id BIGSERIAL PRIMARY KEY,
    job_id BIGINT NOT NULL REFERENCES jobs(id),
    property_id BIGINT REFERENCES property_profiles(id)
        ON DELETE SET NULL,
    application_id BIGINT REFERENCES applications(id),
    client_id BIGINT NOT NULL REFERENCES users(id),
    cleaner_id BIGINT NOT NULL REFERENCES users(id),
    hiring_company_id BIGINT REFERENCES companies(id),
    provider_company_id BIGINT REFERENCES companies(id),
    reminder_24h_sent_at TIMESTAMPTZ,
    reminder_2h_sent_at TIMESTAMPTZ,
    completed_at TIMESTAMP,
    cancelled_at TIMESTAMP,
    cancellation_reason TEXT,
    cancelled_by BIGINT,
    no_show_status VARCHAR(30) NOT NULL DEFAULT 'none',
    no_show_reported_by BIGINT,
    no_show_reported_at TIMESTAMPTZ,
    no_show_reason TEXT,
    no_show_response TEXT,
    no_show_responded_at TIMESTAMPTZ,
    no_show_reviewed_by BIGINT,
    no_show_reviewed_at TIMESTAMPTZ,
    no_show_review_note TEXT,
    closed_at TIMESTAMP,
    closure_status TEXT,
    closure_comment TEXT,
    client_confirmed_completion BOOLEAN NOT NULL DEFAULT FALSE,
    client_would_hire_again BOOLEAN,
    client_rating INTEGER,
    recurring_series_id BIGINT REFERENCES booking_recurring_series(id),
    status TEXT NOT NULL,
    scheduled_at TIMESTAMPTZ NOT NULL,
    scheduled_end_at TIMESTAMPTZ NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

INSERT INTO users (id) VALUES (10), (20);
UPDATE users
SET role = 'cleaner', account_family = 'solo'
WHERE id = 20;

INSERT INTO user_subscriptions (
    user_id, plan_id, status, current_period_end
)
SELECT id, 1, 'active',
       (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'
FROM users
WHERE id IN (10, 11);
INSERT INTO companies (id, owner_id) VALUES (40, 10);

INSERT INTO company_members
    (company_id, user_id, role, status)
VALUES
    (40, 10, 'owner', 'active');
INSERT INTO applications (id, job_id, cleaner_id) VALUES (60, 30, 20);
`)

			if err != nil {
				t.Fatal(err)
			}

			if _, err := db.ExecContext(
				ctx,
				`INSERT INTO property_profiles
                 (id, owner_user_id, company_id)
                 VALUES ($1, $2, $3)`,
				propertyID,
				10,
				tt.company,
			); err != nil {
				t.Fatal(err)
			}

			var jobProperty *uint

			if tt.property != nil &&
				*tt.property == propertyID {
				jobProperty = tt.property
			}

			if _, err := db.ExecContext(
				ctx,
				`INSERT INTO jobs (id, property_id, client_id, company_id) VALUES ($1, $2, 10, $3)`,
				30,
				jobProperty,
				tt.company,
			); err != nil {
				t.Fatal(err)
			}

			start := time.Now().UTC().AddDate(0, 0, 14)

			req := CreateRecurringBookingRequest{
				Frequency:       "weekly",
				Timezone:        "Europe/London",
				LocalStartTime:  "09:00",
				DurationMinutes: 120,
				StartsOn:        start.Format("2006-01-02"),
				EndsOn:          start.AddDate(0, 0, 14).Format("2006-01-02"),
			}

			slots, err := GenerateRecurringSchedule(req)

			if err != nil {
				t.Fatal(err)
			}

			if len(slots) != 3 {
				t.Fatalf("expected 3 slots, got %d", len(slots))
			}

			if tt.rejectSecond {
				constraint := fmt.Sprintf(
					`ALTER TABLE bookings
                     ADD CONSTRAINT reject_second_property_occurrence
                     CHECK (scheduled_at < '%s'::timestamptz)`,
					slots[1].StartAt.UTC().Format(time.RFC3339),
				)

				if _, err := db.ExecContext(
					ctx,
					constraint,
				); err != nil {
					t.Fatal(err)
				}
			}

			repo := NewSQLRecurringBookingRepository(db)

			result, err := repo.CreateSeriesWithBookings(
				ctx,
				CreateRecurringSeriesParams{
					ClientID:        10,
					CleanerID:       20,
					JobID:           30,
					PropertyID:      tt.property,
					HiringCompanyID: tt.company,
					ApplicationID:   &applicationID,
					Frequency:       req.Frequency,
					Timezone:        req.Timezone,
					LocalStartTime:  req.LocalStartTime,
					DurationMinutes: req.DurationMinutes,
					StartsOn:        req.StartsOn,
					EndsOn:          req.EndsOn,
					BufferMinutes:   30,
					Slots:           slots,
				},
			)

			if tt.wantSQLState != "" {
				if err == nil || result != nil {
					t.Fatal("expected failed atomic transaction")
				}

				if tt.wantSQLState == "forbidden" {
					if !errors.Is(err, ErrForbidden) {
						t.Fatalf("expected forbidden property, got %v", err)
					}
				} else {

					var pqErr *pq.Error

					if !errors.As(err, &pqErr) {
						t.Fatalf("expected PostgreSQL error, got %v", err)
					}

					if string(pqErr.Code) != tt.wantSQLState {
						t.Fatalf(
							"expected SQLSTATE %s, got %s",
							tt.wantSQLState,
							pqErr.Code,
						)
					}

					if tt.rejectSecond &&
						pqErr.Constraint != "reject_second_property_occurrence" {
						t.Fatalf(
							"unexpected failed constraint: %s",
							pqErr.Constraint,
						)
					}

				}

				var seriesCount, bookingCount int

				if err := db.QueryRowContext(
					ctx,
					"SELECT COUNT(*) FROM booking_recurring_series",
				).Scan(&seriesCount); err != nil {
					t.Fatal(err)
				}

				if err := db.QueryRowContext(
					ctx,
					"SELECT COUNT(*) FROM bookings",
				).Scan(&bookingCount); err != nil {
					t.Fatal(err)
				}

				if seriesCount != 0 || bookingCount != 0 {
					t.Fatalf(
						"rollback failed: series=%d bookings=%d",
						seriesCount,
						bookingCount,
					)
				}

				t.Log("atomic rollback verified: zero remaining rows")
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if result == nil || result.Series.ID == 0 {
				t.Fatal("missing recurring series")
			}

			if len(result.Occurrences) != 3 {
				t.Fatal("expected exactly three occurrences")
			}

			assertID := func(
				label string,
				actual sql.NullInt64,
				expected *uint,
			) {
				t.Helper()

				if expected == nil {
					if actual.Valid {
						t.Fatalf("%s must be NULL", label)
					}
					return
				}

				if !actual.Valid ||
					actual.Int64 != int64(*expected) {
					t.Fatalf(
						"%s: expected %d, got %+v",
						label,
						*expected,
						actual,
					)
				}
			}

			var storedProperty sql.NullInt64
			var storedApplication sql.NullInt64
			var storedClient, storedCleaner, storedJob uint
			var storedStatus string

			if err := db.QueryRowContext(
				ctx,
				`SELECT property_id, application_id,
                        client_id, cleaner_id, job_id, status
                 FROM booking_recurring_series
                 WHERE id = $1`,
				result.Series.ID,
			).Scan(
				&storedProperty,
				&storedApplication,
				&storedClient,
				&storedCleaner,
				&storedJob,
				&storedStatus,
			); err != nil {
				t.Fatal(err)
			}

			assertID("series property", storedProperty, tt.property)
			assertID("series application", storedApplication, &applicationID)

			if storedClient != 10 ||
				storedCleaner != 20 ||
				storedJob != 30 ||
				storedStatus != "active" {
				t.Fatal("incorrect persisted series attribution")
			}

			if !sameAttributionCompany(
				result.Series.PropertyID,
				tt.property,
			) {
				t.Fatal("incorrect series response property")
			}

			for i, occurrence := range result.Occurrences {
				var bookingProperty sql.NullInt64
				var bookingCompany sql.NullInt64
				var bookingApplication sql.NullInt64

				var bookingClient uint
				var bookingCleaner uint
				var bookingJob uint
				var bookingSeries uint

				var bookingStatus string
				var scheduledAt, scheduledEndAt time.Time

				if err := db.QueryRowContext(
					ctx,
					`SELECT property_id,
                            hiring_company_id,
                            application_id,
                            client_id,
                            cleaner_id,
                            job_id,
                            recurring_series_id,
                            status,
                            scheduled_at,
                            scheduled_end_at
                     FROM bookings
                     WHERE id = $1`,
					occurrence.BookingID,
				).Scan(
					&bookingProperty,
					&bookingCompany,
					&bookingApplication,
					&bookingClient,
					&bookingCleaner,
					&bookingJob,
					&bookingSeries,
					&bookingStatus,
					&scheduledAt,
					&scheduledEndAt,
				); err != nil {
					t.Fatal(err)
				}

				assertID("booking property", bookingProperty, tt.property)
				assertID("booking company", bookingCompany, tt.company)
				assertID("booking application", bookingApplication, &applicationID)

				if bookingClient != 10 ||
					bookingCleaner != 20 ||
					bookingJob != 30 ||
					bookingSeries != result.Series.ID ||
					bookingStatus != "pending" {
					t.Fatal("incorrect occurrence attribution")
				}

				if !scheduledAt.Equal(slots[i].StartAt) ||
					!scheduledEndAt.Equal(slots[i].EndAt) {
					t.Fatal("persisted appointment schedule changed")
				}

				if !sameAttributionCompany(
					occurrence.PropertyID,
					tt.property,
				) {
					t.Fatal("incorrect occurrence response property")
				}

				if occurrence.SeriesID != result.Series.ID {
					t.Fatal("incorrect response series association")
				}
			}

			var seriesCount, bookingCount int

			if err := db.QueryRowContext(
				ctx,
				"SELECT COUNT(*) FROM booking_recurring_series",
			).Scan(&seriesCount); err != nil {
				t.Fatal(err)
			}

			if err := db.QueryRowContext(
				ctx,
				"SELECT COUNT(*) FROM bookings",
			).Scan(&bookingCount); err != nil {
				t.Fatal(err)
			}

			if seriesCount != 1 || bookingCount != 3 {
				t.Fatalf(
					"unexpected persisted rows: series=%d bookings=%d",
					seriesCount,
					bookingCount,
				)
			}

			retrievalRepo := NewSQLRepository(db)

			expectedOccurrences := make(
				map[uint]RecurringBookingOccurrence,
				len(result.Occurrences),
			)

			for _, occurrence := range result.Occurrences {
				expectedOccurrences[occurrence.BookingID] = occurrence
			}

			assertRetrievedBooking := func(
				booking *Booking,
				occurrence RecurringBookingOccurrence,
			) {
				t.Helper()

				if booking == nil {
					t.Fatal("retrieved booking is nil")
				}

				if booking.ID != occurrence.BookingID ||
					booking.JobID != 30 ||
					booking.ClientID != 10 ||
					booking.CleanerID != 20 ||
					booking.Status != "pending" {
					t.Fatal("incorrect retrieved booking identity")
				}

				if !sameAttributionCompany(
					booking.PropertyID,
					tt.property,
				) {
					t.Fatal("retrieved property attribution changed")
				}

				if !sameAttributionCompany(
					booking.HiringCompanyID,
					tt.company,
				) {
					t.Fatal("retrieved hiring company changed")
				}

				if !sameAttributionCompany(
					booking.ApplicationID,
					&applicationID,
				) {
					t.Fatal("retrieved application changed")
				}

				if booking.ProviderCompanyID != nil {
					t.Fatal("unexpected provider company")
				}

				if booking.ScheduledAt == nil ||
					booking.ScheduledEndAt == nil {
					t.Fatal("missing retrieved appointment schedule")
				}

				if !booking.ScheduledAt.Equal(
					occurrence.ScheduledAt,
				) || !booking.ScheduledEndAt.Equal(
					occurrence.ScheduledEndAt,
				) {
					t.Fatal("retrieved appointment schedule changed")
				}

				if booking.NoShowStatus != "none" ||
					booking.ClientConfirmedCompletion {
					t.Fatal("incorrect initial lifecycle state")
				}

				if booking.CreatedAt.IsZero() ||
					booking.UpdatedAt.IsZero() {
					t.Fatal("missing retrieved timestamps")
				}

				encoded, err := json.Marshal(booking)
				if err != nil {
					t.Fatal(err)
				}

				var response map[string]json.RawMessage

				if err := json.Unmarshal(
					encoded,
					&response,
				); err != nil {
					t.Fatal(err)
				}

				rawProperty, exists := response["property_id"]

				if tt.property == nil {
					if exists {
						t.Fatal("legacy property_id must be omitted")
					}

					return
				}

				if !exists {
					t.Fatal("retrieved JSON property_id missing")
				}

				var responseProperty uint

				if err := json.Unmarshal(
					rawProperty,
					&responseProperty,
				); err != nil {
					t.Fatal(err)
				}

				if responseProperty != *tt.property {
					t.Fatal("incorrect retrieved JSON property_id")
				}
			}

			t.Run("get_by_id", func(t *testing.T) {
				for _, occurrence := range result.Occurrences {
					booking, err := retrievalRepo.GetByID(
						ctx,
						occurrence.BookingID,
					)

					if err != nil {
						t.Fatalf(
							"retrieve recurring booking %d: %v",
							occurrence.BookingID,
							err,
						)
					}

					assertRetrievedBooking(booking, occurrence)
				}
			})

			listCases := []struct {
				name   string
				userID uint
			}{
				{
					name:   "client_booking_list",
					userID: 10,
				},
				{
					name:   "cleaner_booking_list",
					userID: 20,
				},
			}

			for _, listCase := range listCases {
				t.Run(listCase.name, func(t *testing.T) {
					retrieved, err := retrievalRepo.ListByUserID(
						ctx,
						listCase.userID,
					)

					if err != nil {
						t.Fatal(err)
					}

					if len(retrieved) != len(result.Occurrences) {
						t.Fatalf(
							"expected %d bookings, got %d",
							len(result.Occurrences),
							len(retrieved),
						)
					}

					seen := make(map[uint]bool)

					for _, booking := range retrieved {
						occurrence, exists := expectedOccurrences[booking.ID]

						if !exists {
							t.Fatalf(
								"unexpected booking %d",
								booking.ID,
							)
						}

						if seen[booking.ID] {
							t.Fatalf(
								"duplicate booking %d",
								booking.ID,
							)
						}

						seen[booking.ID] = true

						assertRetrievedBooking(
							&booking,
							occurrence,
						)
					}
				})
			}

			t.Run("unrelated_user_excluded", func(t *testing.T) {
				if _, err := db.ExecContext(
					ctx,
					"INSERT INTO users (id) VALUES (99)",
				); err != nil {
					t.Fatal(err)
				}

				retrieved, err := retrievalRepo.ListByUserID(
					ctx,
					99,
				)

				if err != nil {
					t.Fatal(err)
				}

				if len(retrieved) != 0 {
					t.Fatal("unrelated user received recurring bookings")
				}
			})

			t.Run("missing_booking", func(t *testing.T) {
				booking, err := retrievalRepo.GetByID(
					ctx,
					999999,
				)

				if booking != nil ||
					!errors.Is(err, ErrBookingNotFound) {
					t.Fatalf(
						"expected booking not found, got %v",
						err,
					)
				}
			})

			t.Log("RECURRING PROPERTY RETRIEVAL VERIFIED")

			cancellationParams := CancelRecurringSeriesParams{
				SeriesID: result.Series.ID,
				UserID:   10,
				Role:     "client",
				Reason:   "Recurring property cancellation test",
			}

			expectedStatuses := make(map[uint]string)

			for _, occurrence := range result.Occurrences {
				expectedStatuses[occurrence.BookingID] = "pending"
			}

			expectedSeriesStatus := "active"

			assertCancellationState := func(t *testing.T) {
				t.Helper()

				var seriesProperty sql.NullInt64
				var seriesStatus string

				if err := db.QueryRowContext(
					ctx,
					`SELECT property_id, status
                     FROM booking_recurring_series
                     WHERE id = $1`,
					result.Series.ID,
				).Scan(
					&seriesProperty,
					&seriesStatus,
				); err != nil {
					t.Fatal(err)
				}

				assertID(
					"series property after cancellation",
					seriesProperty,
					tt.property,
				)

				if seriesStatus != expectedSeriesStatus {
					t.Fatalf(
						"expected series status %s, got %s",
						expectedSeriesStatus,
						seriesStatus,
					)
				}

				for _, occurrence := range result.Occurrences {
					var property sql.NullInt64
					var company sql.NullInt64
					var application sql.NullInt64

					var seriesID, clientID, cleanerID, jobID uint
					var status string
					var scheduledAt, scheduledEndAt time.Time

					if err := db.QueryRowContext(
						ctx,
						`SELECT property_id,
                                hiring_company_id,
                                application_id,
                                recurring_series_id,
                                client_id,
                                cleaner_id,
                                job_id,
                                status,
                                scheduled_at,
                                scheduled_end_at
                         FROM bookings
                         WHERE id = $1`,
						occurrence.BookingID,
					).Scan(
						&property,
						&company,
						&application,
						&seriesID,
						&clientID,
						&cleanerID,
						&jobID,
						&status,
						&scheduledAt,
						&scheduledEndAt,
					); err != nil {
						t.Fatal(err)
					}

					assertID(
						"occurrence property after cancellation",
						property,
						tt.property,
					)

					assertID(
						"occurrence company after cancellation",
						company,
						tt.company,
					)

					assertID(
						"occurrence application after cancellation",
						application,
						&applicationID,
					)

					if seriesID != result.Series.ID ||
						clientID != 10 ||
						cleanerID != 20 ||
						jobID != 30 {
						t.Fatal("cancellation changed booking attribution")
					}

					if status != expectedStatuses[occurrence.BookingID] {
						t.Fatalf(
							"booking %d: unexpected status %s",
							occurrence.BookingID,
							status,
						)
					}

					if !scheduledAt.Equal(occurrence.ScheduledAt) ||
						!scheduledEndAt.Equal(occurrence.ScheduledEndAt) {
						t.Fatal("cancellation changed appointment schedule")
					}
				}

				var seriesCount, bookingCount int

				if err := db.QueryRowContext(
					ctx,
					"SELECT COUNT(*) FROM booking_recurring_series",
				).Scan(&seriesCount); err != nil {
					t.Fatal(err)
				}

				if err := db.QueryRowContext(
					ctx,
					"SELECT COUNT(*) FROM bookings",
				).Scan(&bookingCount); err != nil {
					t.Fatal(err)
				}

				if seriesCount != 1 || bookingCount != 3 {
					t.Fatal("cancellation removed historical rows")
				}
			}

			t.Run("unauthorised_cancellation_preserves_property", func(t *testing.T) {
				params := cancellationParams
				params.UserID = 99

				cancelled, err := repo.CancelRecurringSeries(
					ctx,
					params,
				)

				if cancelled != nil ||
					!errors.Is(err, ErrForbidden) {
					t.Fatalf(
						"expected forbidden cancellation, got %v",
						err,
					)
				}

				assertCancellationState(t)
			})

			t.Run("cancellation_rollback_preserves_property", func(t *testing.T) {
				if _, err := db.ExecContext(ctx, `
                    ALTER TABLE booking_recurring_series
                    ADD CONSTRAINT reject_property_series_cancellation
                    CHECK (status <> 'cancelled')
                `); err != nil {
					t.Fatal(err)
				}

				cancelled, err := repo.CancelRecurringSeries(
					ctx,
					cancellationParams,
				)

				if err == nil || cancelled != nil {
					t.Fatal("expected cancellation transaction failure")
				}

				var pqErr *pq.Error

				if !errors.As(err, &pqErr) ||
					string(pqErr.Code) != "23514" ||
					pqErr.Constraint != "reject_property_series_cancellation" {
					t.Fatalf(
						"unexpected cancellation failure: %v",
						err,
					)
				}

				assertCancellationState(t)

				var modifiedBookings int

				if err := db.QueryRowContext(
					ctx,
					`SELECT COUNT(*)
                     FROM bookings
                     WHERE cancelled_at IS NOT NULL
                        OR cancelled_by IS NOT NULL
                        OR cancellation_reason IS NOT NULL`,
				).Scan(&modifiedBookings); err != nil {
					t.Fatal(err)
				}

				if modifiedBookings != 0 {
					t.Fatal("cancellation metadata survived rollback")
				}

				if _, err := db.ExecContext(ctx, `
                    ALTER TABLE booking_recurring_series
                    DROP CONSTRAINT reject_property_series_cancellation
                `); err != nil {
					t.Fatal(err)
				}
			})

			t.Run("successful_cancellation_preserves_property", func(t *testing.T) {
				completedID := result.Occurrences[0].BookingID
				confirmedID := result.Occurrences[1].BookingID

				if _, err := db.ExecContext(
					ctx,
					`UPDATE bookings
                     SET status = 'completed',
                         completed_at = NOW()
                     WHERE id = $1`,
					completedID,
				); err != nil {
					t.Fatal(err)
				}

				if _, err := db.ExecContext(
					ctx,
					`UPDATE bookings
                     SET status = 'confirmed'
                     WHERE id = $1`,
					confirmedID,
				); err != nil {
					t.Fatal(err)
				}

				cancelled, err := repo.CancelRecurringSeries(
					ctx,
					cancellationParams,
				)

				if err != nil {
					t.Fatal(err)
				}

				if cancelled == nil ||
					cancelled.SeriesID != result.Series.ID ||
					cancelled.CancelledBookings != 2 ||
					cancelled.Status != "cancelled" {
					t.Fatalf(
						"unexpected cancellation result: %+v",
						cancelled,
					)
				}

				expectedSeriesStatus = "cancelled"

				expectedStatuses[completedID] = "completed"
				expectedStatuses[confirmedID] = "cancelled"
				expectedStatuses[result.Occurrences[2].BookingID] = "cancelled"

				assertCancellationState(t)

				var completedAt sql.NullTime
				var cancelledAt sql.NullTime

				if err := db.QueryRowContext(
					ctx,
					`SELECT completed_at, cancelled_at
                     FROM bookings
                     WHERE id = $1`,
					completedID,
				).Scan(
					&completedAt,
					&cancelledAt,
				); err != nil {
					t.Fatal(err)
				}

				if !completedAt.Valid || cancelledAt.Valid {
					t.Fatal("completed appointment history changed")
				}

				for _, occurrence := range result.Occurrences[1:] {
					booking, err := retrievalRepo.GetByID(
						ctx,
						occurrence.BookingID,
					)

					if err != nil {
						t.Fatal(err)
					}

					if booking.Status != "cancelled" ||
						booking.CancelledAt == nil ||
						booking.CancelledBy == nil ||
						*booking.CancelledBy != 10 ||
						booking.CancellationReason != cancellationParams.Reason {
						t.Fatal("incorrect cancellation metadata")
					}

					if !sameAttributionCompany(
						booking.PropertyID,
						tt.property,
					) {
						t.Fatal("cancelled booking retrieval lost property")
					}
				}
			})

			t.Run("repeated_cancellation_preserves_property", func(t *testing.T) {
				if expectedSeriesStatus != "cancelled" {
					t.Fatal("successful cancellation prerequisite failed")
				}

				cancelled, err := repo.CancelRecurringSeries(
					ctx,
					cancellationParams,
				)

				if cancelled != nil ||
					!errors.Is(err, ErrBookingConflict) {
					t.Fatalf(
						"expected cancellation conflict, got %v",
						err,
					)
				}

				assertCancellationState(t)
			})

			t.Log("RECURRING PROPERTY CANCELLATION VERIFIED")

			t.Log("series and all three appointments verified in PostgreSQL")
		})
	}
}
