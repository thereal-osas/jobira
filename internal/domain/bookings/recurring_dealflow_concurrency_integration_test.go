package bookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_RecurringDealFlowConcurrency(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = adminDB.Close() })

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

	schema := fmt.Sprintf(
		"recurring_booking_test_%d",
		time.Now().UnixNano(),
	)

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanupCtx, cleanupCancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cleanupCancel()

		_, err := adminDB.ExecContext(
			cleanupCtx,
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if err != nil {
			t.Errorf("cleanup schema: %v", err)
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
	defer db.Close()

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

CREATE TABLE jobs (
    id BIGINT PRIMARY KEY,
    client_id BIGINT NOT NULL REFERENCES users(id),
    company_id BIGINT NULL,
    property_id BIGINT NULL
);

CREATE TABLE applications (
 updated_at TIMESTAMPTZ DEFAULT NOW(),
 status TEXT DEFAULT 'pending',
    id BIGINT PRIMARY KEY,
    job_id BIGINT,
    cleaner_id BIGINT,
    talent_pool_entry_id BIGINT NULL
);
CREATE TABLE dealflow_negotiations (    accepted_attempt INTEGER,
    resolved_at TIMESTAMPTZ,
    updated_at TIMESTAMPTZ DEFAULT NOW(),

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

CREATE TABLE bookings (
    property_id BIGINT NULL,
id BIGSERIAL PRIMARY KEY,
job_id BIGINT NOT NULL REFERENCES jobs(id),
application_id BIGINT REFERENCES applications(id),
client_id BIGINT NOT NULL REFERENCES users(id),
cleaner_id BIGINT NOT NULL REFERENCES users(id),
hiring_company_id BIGINT,
status TEXT NOT NULL DEFAULT 'pending',
scheduled_at TIMESTAMPTZ,
scheduled_end_at TIMESTAMPTZ,
created_at TIMESTAMP NOT NULL DEFAULT NOW(),
updated_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE booking_recurring_series (
    property_id BIGINT NULL,
id BIGSERIAL PRIMARY KEY,
client_id BIGINT NOT NULL REFERENCES users(id),
cleaner_id BIGINT NOT NULL REFERENCES users(id),
job_id BIGINT NOT NULL REFERENCES jobs(id),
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

ALTER TABLE bookings
ADD COLUMN recurring_series_id BIGINT
REFERENCES booking_recurring_series(id);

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
INSERT INTO jobs (id, client_id) VALUES (30, 10);
INSERT INTO applications (id, job_id, cleaner_id) VALUES (40, 30, 20);

UPDATE applications SET status = 'pending' WHERE id = 40;

CREATE TABLE dealflow_offers (
    negotiation_id BIGINT NOT NULL,
    attempt_number INTEGER NOT NULL,
    amount_pence BIGINT NOT NULL,
    currency TEXT NOT NULL,
    rate_type TEXT NOT NULL,
    payment_method TEXT NOT NULL,
    proposer_side TEXT NOT NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    PRIMARY KEY (negotiation_id, attempt_number)
);

CREATE TABLE booking_rate_agreements (
    id BIGSERIAL PRIMARY KEY,
    booking_id BIGINT UNIQUE NOT NULL REFERENCES bookings(id),
    amount_pence BIGINT NOT NULL,
    currency TEXT NOT NULL,
    rate_type TEXT NOT NULL,
    payment_method TEXT NOT NULL,
    version INTEGER NOT NULL DEFAULT 1,
    client_approved_at TIMESTAMPTZ,
    cleaner_approved_at TIMESTAMPTZ,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE conversations (
    id BIGSERIAL PRIMARY KEY,
    application_id BIGINT NOT NULL,
    client_id BIGINT NOT NULL,
    cleaner_id BIGINT NOT NULL,
    booking_id BIGINT,
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

INSERT INTO dealflow_negotiations (
    id, application_id, status, accepted_attempt, resolved_at
) VALUES (80, 40, 'accepted', 1, NOW());

INSERT INTO dealflow_offers (
    negotiation_id, attempt_number, amount_pence,
    currency, rate_type, payment_method, proposer_side
) VALUES (80, 1, 1750, 'GBP', 'hourly', 'bank_transfer', 'client');

INSERT INTO conversations (
    application_id, client_id, cleaner_id
) VALUES (40, 10, 20);
`)
	if err != nil {
		t.Fatal(err)
	}

	req := CreateRecurringBookingRequest{
		Frequency:       "weekly",
		Timezone:        "Europe/London",
		LocalStartTime:  "09:00",
		DurationMinutes: 120,
		StartsOn:        "2027-03-22",
		EndsOn:          "2027-04-05",
	}

	slots, err := GenerateRecurringSchedule(req)
	if err != nil {
		t.Fatal(err)
	}

	applicationID := uint(40)

	repo := NewSQLRecurringBookingRepository(db)

	start := make(chan struct{})
	outcomes := make(chan error, 2)

	for i := 0; i < 2; i++ {
		go func() {
			<-start
			_, createErr := repo.CreateSeriesWithBookings(
				ctx,
				CreateRecurringSeriesParams{
					ClientID:        10,
					CleanerID:       20,
					JobID:           30,
					ApplicationID:   &applicationID,
					Frequency:       req.Frequency,
					Timezone:        req.Timezone,
					LocalStartTime:  req.LocalStartTime,
					DurationMinutes: req.DurationMinutes,
					StartsOn:        req.StartsOn,
					EndsOn:          req.EndsOn,
					Slots:           slots,
				},
			)
			outcomes <- createErr
		}()
	}

	close(start)

	successes := 0
	duplicates := 0

	for i := 0; i < 2; i++ {
		select {
		case outcome := <-outcomes:
			if outcome == nil {
				successes++
			} else if errors.Is(outcome, ErrBookingExists) {
				duplicates++
			} else {
				t.Fatalf("unexpected concurrent outcome: %v", outcome)
			}
		case <-ctx.Done():
			t.Fatal(ctx.Err())
		}
	}

	t.Run("single_successful_handover", func(t *testing.T) {
		if successes != 1 || duplicates != 1 {
			t.Fatalf(
				"expected one success and one duplicate, got %d/%d",
				successes, duplicates,
			)
		}
	})

	for _, check := range []struct {
		table    string
		expected int
	}{
		{"booking_recurring_series", 1},
		{"bookings", 3},
		{"booking_rate_agreements", 3},
	} {
		t.Run(check.table+"_unique", func(t *testing.T) {
			var count int

			if err := db.QueryRowContext(
				ctx,
				"SELECT COUNT(*) FROM "+check.table,
			).Scan(&count); err != nil {
				t.Fatal(err)
			}

			if count != check.expected {
				t.Fatalf(
					"expected %d rows, got %d",
					check.expected, count,
				)
			}
		})
	}

	t.Run("single_negotiation_link", func(t *testing.T) {
		var count int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM dealflow_negotiations
            WHERE id = 80 AND booking_id IS NOT NULL
        `).Scan(&count); err != nil {
			t.Fatal(err)
		}

		if count != 1 {
			t.Fatal("incorrect negotiation linkage")
		}
	})
}
