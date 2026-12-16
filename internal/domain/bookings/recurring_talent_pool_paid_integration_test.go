package bookings

import (
	"context"
	"database/sql"

	"fmt"

	"os"
	"testing"
	"time"

	"github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
	"github.com/rodrigueghenda/jobira/internal/domain/favorites"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

func TestIntegration_RecurringTalentPoolPaid(t *testing.T) {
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

	_ = repo
	_ = slots
	_ = applicationID

	_, err = db.ExecContext(ctx, `
        CREATE TABLE company_talent_pool (
            id BIGINT PRIMARY KEY,
            company_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            status TEXT NOT NULL
        );

        INSERT INTO company_talent_pool (
            id, company_id, cleaner_id, status
        ) VALUES (90, 50, 20, 'accepted');

        UPDATE jobs SET company_id = 50 WHERE id = 30;
        UPDATE applications
        SET talent_pool_entry_id = 90
        WHERE id = 40;

        INSERT INTO subscription_plans (
            id, role_type, plan_type,
            subscription_tier, posting_included,
            job_post_limit, billing_interval, is_active
        ) VALUES (
            90, 'cleaner', 'solo',
            'standard', FALSE, 0, 'monthly', TRUE
        );

        INSERT INTO user_subscriptions (
            user_id, plan_id, status, current_period_end
        ) VALUES (
            20, 90, 'active', NOW() + INTERVAL '30 days'
        );
    `)

	if err != nil {
		t.Fatal(err)
	}

	mutate := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	mutate(`
        CREATE TABLE companies (
            id BIGINT PRIMARY KEY,
            owner_id BIGINT NOT NULL,
            account_type TEXT NOT NULL
        );

        CREATE TABLE company_members (
            company_id BIGINT NOT NULL,
            user_id BIGINT NOT NULL,
            role TEXT NOT NULL,
            status TEXT NOT NULL
        );

        CREATE TABLE blocked_cleaners (
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL
        );

        UPDATE users
        SET role='company',account_family='company'
        WHERE id=10;

        UPDATE subscription_plans
        SET role_type='company',plan_type='company'
        WHERE id=1;

        INSERT INTO companies
            (id,owner_id,account_type)
        VALUES (50,10,'company');
        INSERT INTO company_members
            (company_id,user_id,role,status)
        VALUES (50,10,'owner','active');
    `)

	t.Run("paid_talent_pool_authorization", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		err = favorites.AuthorizeTalentPoolBookingInTransaction(
			ctx, tx, 30, 10, 20, &applicationID,
		)

		if err != nil {
			t.Fatalf("Talent Pool authorization failed: %T: %v", err, err)
		}
	})

	if t.Failed() {
		return
	}
	companyID := uint(50)

	t.Run("booking_security_and_entitlement", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()

		if err := bookingsecurity.LockBookingUsers(
			ctx, tx, 10, 20,
		); err != nil {
			t.Fatalf("participant authorization: %v", err)
		}

		if err := bookingsecurity.LockPermissions(
			ctx, tx, 10, &companyID, nil,
		); err != nil {
			t.Fatalf("company membership authorization: %v", err)
		}

		allowed, err := subscriptionaccess.CanUseRepeatBookingInTransaction(
			ctx, tx, 10,
		)

		if err != nil || !allowed {
			t.Fatalf("paid customer entitlement: allowed=%v error=%v", allowed, err)
		}

		if err := bookingsecurity.LockJobAttribution(
			ctx, tx, 30, 10, &companyID, nil,
		); err != nil {
			t.Fatalf("job attribution authorization: %v", err)
		}
	})

	if t.Failed() {
		return
	}
	t.Run("paid_company_and_cleaner_create_series", func(t *testing.T) {
		_, err := repo.CreateSeriesWithBookings(
			ctx,
			CreateRecurringSeriesParams{
				ClientID:        10,
				CleanerID:       20,
				JobID:           30,
				ApplicationID:   &applicationID,
				HiringCompanyID: &companyID,
				Frequency:       req.Frequency,
				Timezone:        req.Timezone,
				LocalStartTime:  req.LocalStartTime,
				DurationMinutes: req.DurationMinutes,
				StartsOn:        req.StartsOn,
				EndsOn:          req.EndsOn,
				Slots:           slots,
			},
		)

		if err != nil {
			t.Fatalf("eligible Talent Pool recurring creation failed: %v", err)
		}
	})

	// Stop persistence assertions if creation failed.
	if t.Failed() {
		return
	}
	checks := []struct {
		name     string
		query    string
		expected int
	}{
		{
			"single_series_persisted",
			"SELECT COUNT(*) FROM booking_recurring_series",
			1,
		},
		{
			"three_appointments_persisted",
			"SELECT COUNT(*) FROM bookings WHERE job_id=30 AND application_id=40 AND client_id=10 AND cleaner_id=20 AND hiring_company_id=50",
			3,
		},
		{
			"accepted_relationship_preserved",
			"SELECT COUNT(*) FROM company_talent_pool WHERE id=90 AND status='accepted'",
			1,
		},
		{
			"application_provenance_preserved",
			"SELECT COUNT(*) FROM applications WHERE id=40 AND talent_pool_entry_id=90",
			1,
		},
		{
			"accepted_terms_inherited",
			"SELECT COUNT(*) FROM booking_rate_agreements WHERE amount_pence=1750 AND currency='GBP' AND rate_type='hourly' AND payment_method='bank_transfer'",
			3,
		},
		{
			"fresh_mutual_approval_required",
			"SELECT COUNT(*) FROM booking_rate_agreements WHERE client_approved_at IS NULL AND cleaner_approved_at IS NULL",
			3,
		},
		{
			"negotiation_linked_once",
			"SELECT COUNT(*) FROM dealflow_negotiations WHERE id=80 AND booking_id IS NOT NULL",
			1,
		},
		{
			"conversation_linked_once",
			"SELECT COUNT(*) FROM conversations WHERE application_id=40 AND booking_id IS NOT NULL",
			1,
		},
	}

	for _, check := range checks {
		t.Run(check.name, func(t *testing.T) {
			var count int
			err := db.QueryRowContext(ctx, check.query).Scan(&count)

			if err != nil || count != check.expected {
				t.Fatalf("expected %d, got %d: %v",
					check.expected, count, err)
			}
		})
	}
}
