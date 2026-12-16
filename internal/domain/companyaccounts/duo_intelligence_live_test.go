package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestDuoIntelligenceLive(t *testing.T) {
	raw := os.Getenv("JOBIRA_DUO_TEST_DATABASE_URL")

	if raw == "" {
		t.Fatal("Dedicated Duo test database URL required")
	}

	parsed, err := url.Parse(raw)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Only localhost:5433/jobira_test is permitted")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 90*time.Second,
	)
	defer cancel()

	base, err := sql.Open("postgres", raw)
	if err != nil {
		t.Fatal(err)
	}
	defer base.Close()

	var version int
	var dirty bool

	err = base.QueryRowContext(ctx,
		"SELECT version, dirty FROM public.schema_migrations",
	).Scan(&version, &dirty)

	if err != nil || dirty || (version != 74 && version != 78) {
		t.Fatalf("Migration guard failed: %d %v %v",
			version, dirty, err)
	}

	schema := fmt.Sprintf("duo227_%d", time.Now().UnixNano())

	if _, err := base.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 15*time.Second,
		)
		defer stop()

		if _, err := base.ExecContext(
			cleanup, "DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("Fixture cleanup failed: %v", err)
		}
	}()

	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()

	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(statement string, args ...interface{}) {
		t.Helper()

		if _, err := db.ExecContext(
			ctx, statement, args...,
		); err != nil {
			t.Fatal(err)
		}
	}

	exec(`
        CREATE TABLE users (
            id bigint PRIMARY KEY,
            full_name text NOT NULL,
            role text NOT NULL,
            account_family text NOT NULL,
            account_status text NOT NULL
        );

        CREATE TABLE companies (
            id bigint PRIMARY KEY,
            owner_id bigint NOT NULL,
            name text NOT NULL,
            account_type text NOT NULL
        );

        CREATE TABLE company_members (
            company_id bigint NOT NULL,
            user_id bigint NOT NULL,
            role text NOT NULL,
            status text NOT NULL,
            PRIMARY KEY(company_id,user_id)
        );

        CREATE TABLE bookings (
            id bigint PRIMARY KEY,
            provider_company_id bigint,
            status text NOT NULL,
            client_confirmed_completion boolean DEFAULT false,
            scheduled_at timestamp,
            scheduled_end_at timestamp,
            completed_at timestamp,
            closed_at timestamp
        );

        CREATE TABLE booking_rate_agreements (
            id bigint PRIMARY KEY,
            booking_id bigint NOT NULL,
            version integer NOT NULL,
            rate_type text NOT NULL,
            amount_pence bigint NOT NULL,
            currency text NOT NULL,
            client_approved_at timestamp,
            cleaner_approved_at timestamp
        );

        CREATE TABLE subscription_plans (
            id bigint PRIMARY KEY,
            role_type text NOT NULL,
            plan_type text NOT NULL,
            subscription_tier text NOT NULL
        );

        CREATE TABLE user_subscriptions (
            user_id bigint NOT NULL,
            plan_id bigint NOT NULL,
            status text NOT NULL,
            current_period_end timestamp NOT NULL,
            cancel_at timestamp
        );
    `)

	exec(`
        INSERT INTO users VALUES
            (1,'Duo Owner','cleaner','duo','active'),
            (2,'Duo Partner','cleaner','solo','active'),
            (3,'Outsider','cleaner','solo','active'),
            (4,'Inactive Partner','cleaner','solo','suspended'),
            (5,'Team Owner','cleaner','small_team','active');

        INSERT INTO companies VALUES
            (10,1,'Acceptance Duo','duo'),
            (20,5,'Other Workspace','small_team');

        INSERT INTO company_members VALUES
            (10,1,'owner','active'),
            (10,2,'cleaner','active'),
            (10,4,'cleaner','active'),
            (20,5,'owner','active');

        INSERT INTO subscription_plans VALUES
            (1,'cleaner','duo','standard'),
            (2,'cleaner','duo','premium');

        INSERT INTO user_subscriptions VALUES
            (1,1,'active',
             (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days',
             NULL);
    `)

	exec(`
        INSERT INTO bookings VALUES
            (1,10,'closed',true,
             NOW()-INTERVAL '2 days',
             NOW()-INTERVAL '2 days'+INTERVAL '2 hours',
             NOW()-INTERVAL '2 days',
             NOW()-INTERVAL '2 days'),

            (2,10,'completed',true,
             NOW()-INTERVAL '40 days',
             NOW()-INTERVAL '40 days'+INTERVAL '3 hours',
             NOW()-INTERVAL '40 days',NULL),

            (3,10,'closed',true,
             NOW()-INTERVAL '1 day',
             NOW()-INTERVAL '1 day'+INTERVAL '1 hour',
             NOW()-INTERVAL '1 day',
             NOW()-INTERVAL '1 day'),

            (4,10,'confirmed',false,
             NOW()+INTERVAL '2 days',
             NOW()+INTERVAL '2 days'+INTERVAL '2 hours',
             NULL,NULL),

            (5,10,'cancelled',false,NULL,NULL,NULL,NULL),

            (6,10,'completed',false,
             NOW()-INTERVAL '3 days',
             NOW()-INTERVAL '3 days'+INTERVAL '1 hour',
             NOW()-INTERVAL '3 days',NULL),

            (7,20,'closed',true,
             NOW()-INTERVAL '1 day',
             NOW()-INTERVAL '1 day'+INTERVAL '2 hours',
             NOW()-INTERVAL '1 day',
             NOW()-INTERVAL '1 day'),

            (8,NULL,'closed',true,
             NOW()-INTERVAL '1 day',
             NOW()-INTERVAL '1 day'+INTERVAL '2 hours',
             NOW()-INTERVAL '1 day',
             NOW()-INTERVAL '1 day');

        INSERT INTO booking_rate_agreements VALUES
            (1,1,1,'fixed',5000,'GBP',NOW(),NOW()),
            (2,1,2,'fixed',8000,'GBP',NOW(),NOW()),
            (3,2,1,'hourly',1250,'GBP',NOW(),NOW()),
            (4,3,1,'fixed',9000,'GBP',NOW(),NULL),
            (5,4,1,'fixed',4800,'GBP',NOW(),NOW()),
            (6,6,1,'fixed',7000,'GBP',NOW(),NOW()),
            (7,7,1,'fixed',99999,'GBP',NOW(),NOW()),
            (8,8,1,'fixed',99999,'GBP',NOW(),NOW());
    `)

	repo := NewSQLRepository(db)

	dashboard := func(t *testing.T, requester uint) DuoPartnershipDashboard {
		t.Helper()

		result, err := repo.GetDuoPartnershipDashboard(
			ctx, 10, requester,
		)

		if err != nil {
			t.Fatal(err)
		}

		return result
	}

	t.Run("01_owner_dashboard", func(t *testing.T) {
		result := dashboard(t, 1)

		if result.CompanyID != 10 ||
			result.OwnerID != 1 ||
			result.Currency != "GBP" ||
			result.PaymentReceiptVerified {
			t.Fatalf("Incorrect dashboard: %+v", result)
		}
	})

	t.Run("02_active_partner_access", func(t *testing.T) {
		result := dashboard(t, 2)

		if result.OwnerID != 1 ||
			result.ActivePartners != 2 ||
			!result.PartnershipReady {
			t.Fatalf("Incorrect partnership: %+v", result)
		}
	})

	t.Run("03_workspace_isolation", func(t *testing.T) {
		for _, actor := range []uint{3, 4, 5} {
			_, err := repo.GetDuoPartnershipDashboard(
				ctx, 10, actor,
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("Unauthorized actor %d: %v", actor, err)
			}
		}

		_, err := repo.GetDuoPartnershipDashboard(ctx, 20, 5)

		if !errors.Is(err, ErrForbidden) {
			t.Fatal("Non-Duo workspace accepted")
		}
	})

	t.Run("04_active_partner_capacity", func(t *testing.T) {
		result := dashboard(t, 1)

		if result.PartnerCapacity != 2 ||
			len(result.Partners) != 2 ||
			result.Partners[0].UserID != 1 ||
			result.Partners[1].UserID != 2 {
			t.Fatalf("Incorrect partners: %+v", result.Partners)
		}
	})

	t.Run("05_booking_attribution", func(t *testing.T) {
		result := dashboard(t, 1)

		if result.TotalBookings != 6 ||
			result.CompletedBookings != 4 ||
			result.ConfirmedCompletions != 3 ||
			result.UpcomingBookings != 1 ||
			result.CancelledBookings != 1 {
			t.Fatalf("Incorrect booking totals: %+v", result)
		}
	})

	t.Run("06_latest_fixed_agreement", func(t *testing.T) {
		result := dashboard(t, 1)

		if result.EstimatedFixedValuePence != 8000 {
			t.Fatalf("Incorrect fixed value: %+v", result)
		}
	})

	t.Run("07_hourly_and_combined_earnings", func(t *testing.T) {
		result := dashboard(t, 1)

		if result.EstimatedHourlyValuePence != 3750 ||
			result.EstimatedTotalValuePence != 11750 ||
			result.ScheduledCleaningMinutes != 360 ||
			result.BookingsWithoutApprovedRate != 1 {
			t.Fatalf("Incorrect earnings: %+v", result)
		}
	})

	t.Run("08_recent_and_upcoming_values", func(t *testing.T) {
		result := dashboard(t, 1)

		if result.EstimatedLast30DaysPence != 8000 ||
			result.EstimatedUpcomingValuePence != 4800 {
			t.Fatalf("Incorrect period values: %+v", result)
		}
	})

	t.Run("09_shared_standard_premium_entitlement", func(t *testing.T) {
		for _, plan := range []int{1, 2} {
			exec(
				"UPDATE user_subscriptions SET plan_id=$1 WHERE user_id=1",
				plan,
			)

			for _, actor := range []uint{1, 2} {
				if err := repo.AuthorizeDuoIntelligence(
					ctx, 10, actor,
				); err != nil {
					t.Fatalf("Plan %d actor %d: %v", plan, actor, err)
				}
			}
		}

		if err := repo.AuthorizeDuoIntelligence(
			ctx, 10, 3,
		); !errors.Is(err, ErrForbidden) {
			t.Fatalf("Outsider entitlement: %v", err)
		}
	})

	t.Run("10_incomplete_partnership", func(t *testing.T) {
		exec(`
            UPDATE company_members
            SET status='inactive'
            WHERE company_id=10 AND user_id=2
        `)

		result := dashboard(t, 1)

		if result.ActivePartners != 1 ||
			result.PartnershipReady {
			t.Fatalf("Incorrect incomplete partnership: %+v", result)
		}

		if err := repo.AuthorizeDuoIntelligence(
			ctx, 10, 2,
		); !errors.Is(err, ErrForbidden) {
			t.Fatalf("Inactive partner retained access: %v", err)
		}
	})
}
