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

func TestCompanyWorkforceLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_COMPANY_WORKFORCE_TEST_DATABASE_URL")

	if dsn == "" {
		t.Fatal("Cleaning Company acceptance database URL required")
	}

	parsed, err := url.Parse(dsn)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Only the local jobira_test database is permitted")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	control, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer control.Close()

	var version int
	var dirty bool

	err = control.QueryRowContext(ctx, `
        SELECT version, dirty
        FROM public.schema_migrations
    `).Scan(&version, &dirty)

	if err != nil || version != 74 || dirty {
		t.Fatalf("Unsafe migration state: %d %v %v",
			version, dirty, err)
	}

	schema := fmt.Sprintf(
		"company229_%d", time.Now().UnixNano(),
	)

	if _, err := control.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanupCtx, cleanupCancel :=
			context.WithTimeout(
				context.Background(), 15*time.Second,
			)
		defer cleanupCancel()

		if _, err := control.ExecContext(
			cleanupCtx,
			"DROP SCHEMA "+schema+" CASCADE",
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

	_, err = db.ExecContext(ctx, `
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
            PRIMARY KEY (company_id,user_id)
        );

        CREATE TABLE bookings (
            id bigint PRIMARY KEY,
            cleaner_id bigint NOT NULL,
            provider_company_id bigint,
            status text NOT NULL,
            client_confirmed_completion boolean NOT NULL,
            scheduled_at timestamp,
            scheduled_end_at timestamp,
            completed_at timestamp,
            closed_at timestamp
        );

        CREATE TABLE booking_rate_agreements (
            id bigint PRIMARY KEY,
            booking_id bigint NOT NULL,
            rate_type text NOT NULL,
            amount_pence bigint NOT NULL,
            currency text NOT NULL,
            version integer NOT NULL,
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
            id bigint PRIMARY KEY,
            user_id bigint NOT NULL,
            plan_id bigint NOT NULL,
            status text NOT NULL,
            current_period_end timestamp NOT NULL,
            cancel_at timestamp
        );

        CREATE TABLE company_talent_pool (
            id bigint PRIMARY KEY,
            company_id bigint NOT NULL,
            cleaner_id bigint NOT NULL,
            status text NOT NULL
        );

        INSERT INTO company_talent_pool VALUES
            (1,10,100,'pending'),
            (2,10,101,'pending'),
            (3,10,102,'accepted'),
            (4,10,103,'accepted'),
            (5,10,104,'accepted'),
            (6,10,105,'declined'),
            (7,10,106,'withdrawn'),
            (8,10,107,'removed'),
            (9,20,108,'accepted'),
            (10,10,109,'pending'),
            (11,10,110,'expired');

        ALTER TABLE company_talent_pool
        ADD COLUMN expires_at timestamptz
        NOT NULL DEFAULT NOW() + INTERVAL '720 hours';

        UPDATE company_talent_pool
        SET expires_at = NOW() - INTERVAL '1 hour'
        WHERE id IN (10,11);

        INSERT INTO users VALUES
            (1,'Owner','company','company','active'),
            (2,'Cleaner A','cleaner','solo','active'),
            (3,'Cleaner B','cleaner','solo','active'),
            (4,'Suspended','cleaner','solo','suspended'),
            (5,'Inactive','cleaner','solo','active'),
            (6,'Other Owner','company','company','active'),
            (7,'Duo Owner','cleaner','duo','active'),
            (8,'Administrator','cleaner','solo','active');

        INSERT INTO companies VALUES
            (10,1,'Cleaning Company','company'),
            (20,6,'Other Team','company'),
            (30,7,'Duo','duo');

        INSERT INTO company_members VALUES
            (10,1,'owner','active'),
            (10,2,'cleaner','active'),
            (10,3,'cleaner','active'),
            (10,4,'cleaner','active'),
            (10,5,'cleaner','inactive'),
            (20,6,'owner','active'),
            (30,7,'owner','active'),
            (10,8,'admin','active');

        INSERT INTO subscription_plans VALUES
            (1,'company','company','standard'),
            (2,'company','company','premium');

        INSERT INTO user_subscriptions VALUES
            (1,1,1,'active',
                (NOW() AT TIME ZONE 'UTC')+
                INTERVAL '30 days',NULL);

        INSERT INTO bookings VALUES
            (1,1,10,'closed',true,
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '2 days',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '2 days'+INTERVAL '2 hours',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '1 day'),

            (2,2,10,'completed',true,
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '40 days',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '40 days'+INTERVAL '3 hours',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '39 days',
                NULL),

            (3,3,10,'closed',true,
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '3 days',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '3 days'+INTERVAL '1 hour',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '2 days',
                (NOW() AT TIME ZONE 'UTC')-INTERVAL '2 days'),

            (4,2,10,'confirmed',false,
                (NOW() AT TIME ZONE 'UTC')+INTERVAL '2 days',
                (NOW() AT TIME ZONE 'UTC')+INTERVAL '2 days'+INTERVAL '2 hours',
                NULL,NULL),

            (5,3,10,'cancelled',false,
                NULL,NULL,NULL,NULL),

            (6,1,10,'completed',false,
                NULL,NULL,NULL,NULL),

            (7,2,20,'closed',true,
                NULL,NULL,NULL,NULL),

            (8,2,NULL,'closed',true,
                NULL,NULL,NULL,NULL);

        INSERT INTO booking_rate_agreements VALUES
            (1,1,'fixed',6000,'GBP',1,NOW(),NOW()),
            (2,1,'fixed',8000,'GBP',2,NOW(),NOW()),
            (3,2,'hourly',1250,'GBP',1,NOW(),NOW()),
            (4,3,'fixed',9000,'GBP',1,NOW(),NULL),
            (5,4,'fixed',4800,'GBP',1,NOW(),NOW()),
            (6,6,'fixed',7000,'GBP',1,NOW(),NOW()),
            (7,7,'fixed',99000,'GBP',1,NOW(),NOW()),
            (8,8,'fixed',88000,'GBP',1,NOW(),NOW());
    `)

	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	dashboard := func(t *testing.T) CompanyWorkforceDashboard {
		t.Helper()

		result, err := repo.GetCompanyWorkforceDashboard(
			ctx, 10, 1,
		)

		if err != nil {
			t.Fatal(err)
		}

		return result
	}

	t.Run("01_owner_dashboard", func(t *testing.T) {
		result := dashboard(t)

		if result.CompanyID != 10 ||
			result.OwnerID != 1 ||
			result.Name != "Cleaning Company" {
			t.Fatalf("Incorrect workspace: %+v", result)
		}
	})

	t.Run("02_member_privacy", func(t *testing.T) {
		for _, id := range []uint{2, 3, 4, 5, 8} {
			_, err := repo.GetCompanyWorkforceDashboard(
				ctx, 10, id,
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("Unauthorized member %d: %v", id, err)
			}
		}
	})

	t.Run("03_workspace_and_family_isolation", func(t *testing.T) {
		for _, pair := range [][2]uint{
			{20, 1}, {10, 6}, {30, 7},
		} {
			_, err := repo.GetCompanyWorkforceDashboard(
				ctx, pair[0], pair[1],
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("Workspace isolation failed: %v", err)
			}
		}
	})

	t.Run("04_active_workforce", func(t *testing.T) {
		result := dashboard(t)

		if result.ActiveMembers != 3 ||
			len(result.Members) != 3 {
			t.Fatalf("Incorrect workforce: %+v", result)
		}

		if result.ActiveInternalCleaners != 2 ||
			result.ActiveAdministrators != 1 ||
			result.ActiveWorkspaceOwners != 1 ||
			result.InternalSeatsUsed != 4 {
			t.Fatalf("Incorrect internal seat separation: %+v", result)
		}

		for i, member := range result.Members {
			if member.UserID != uint(i+1) {
				t.Fatalf("Unexpected member: %+v", member)
			}
		}
	})

	t.Run("05_booking_attribution", func(t *testing.T) {
		result := dashboard(t)

		if result.TotalBookings != 6 ||
			result.CompletedBookings != 4 ||
			result.ConfirmedCompletions != 3 ||
			result.UpcomingBookings != 1 ||
			result.CancelledBookings != 1 {
			t.Fatalf("Incorrect booking totals: %+v", result)
		}
	})

	t.Run("06_member_performance", func(t *testing.T) {
		result := dashboard(t)

		expectedMinutes := []int64{120, 180, 60}

		for i, member := range result.Members {
			if member.AttributedBookings != 2 ||
				member.ConfirmedCompletions != 1 ||
				member.ScheduledCleaningMinutes != expectedMinutes[i] {
				t.Fatalf("Incorrect member performance: %+v", member)
			}
		}

		if result.Members[1].UpcomingBookings != 1 ||
			result.Members[2].CancelledBookings != 1 {
			t.Fatal("Individual booking status attribution failed")
		}
	})

	t.Run("07_approved_rate_calculations", func(t *testing.T) {
		result := dashboard(t)

		if result.EstimatedFixedValuePence != 8000 ||
			result.EstimatedHourlyValuePence != 3750 ||
			result.EstimatedTotalValuePence != 11750 ||
			result.BookingsWithoutApprovedRate != 1 ||
			result.PaymentReceiptVerified {
			t.Fatalf("Incorrect estimated values: %+v", result)
		}
	})

	t.Run("08_recent_and_upcoming_workload", func(t *testing.T) {
		result := dashboard(t)

		if result.EstimatedLast30DaysPence != 8000 ||
			result.EstimatedUpcomingValuePence != 4800 ||
			result.ScheduledCleaningMinutes != 360 {
			t.Fatalf("Incorrect workload: %+v", result)
		}
	})

	t.Run("09_paid_owner_entitlement", func(t *testing.T) {
		if err := repo.AuthorizeCompanyWorkforce(
			ctx, 10, 1,
		); err != nil {
			t.Fatal(err)
		}

		if _, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions SET plan_id=2 WHERE id=1
        `); err != nil {
			t.Fatal(err)
		}

		if err := repo.AuthorizeCompanyWorkforce(
			ctx, 10, 1,
		); err != nil {
			t.Fatal(err)
		}

		if err := repo.AuthorizeCompanyWorkforce(
			ctx, 10, 2,
		); !errors.Is(err, ErrForbidden) {
			t.Fatalf("Member entitlement bypass: %v", err)
		}
	})

	t.Run("11_talent_pool_database_aggregation", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET plan_id = 2
            WHERE id = 1
        `); err != nil {
			t.Fatal(err)
		}

		t.Cleanup(func() {
			if _, err := db.ExecContext(ctx, `
                UPDATE user_subscriptions
                SET plan_id = 1
                WHERE id = 1
            `); err != nil {
				t.Error(err)
			}
		})
		result, err := repo.GetCompanyTalentPoolIntelligence(
			ctx, 10, 1,
		)

		if err != nil {
			t.Fatal(err)
		}

		if result.Tier != "premium" ||
			result.Capacity != 50 ||
			result.Pending != 2 ||
			result.Accepted != 3 ||
			result.Declined != 1 ||
			result.Withdrawn != 1 ||
			result.Removed != 1 ||
			result.Expired != 2 ||
			result.UsedCapacity != 5 ||
			result.RemainingCapacity != 45 ||
			!result.CanInvite ||
			!result.BulkInvitationsAllowed {
			t.Fatalf("Incorrect Premium Talent Pool: %+v", result)
		}

		if _, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET plan_id = 1
            WHERE id = 1
        `); err != nil {
			t.Fatal(err)
		}

		result, err = repo.GetCompanyTalentPoolIntelligence(
			ctx, 10, 1,
		)

		if err != nil ||
			result.Tier != "standard" ||
			result.Capacity != 15 ||
			result.UsedCapacity != 5 ||
			result.RemainingCapacity != 10 ||
			result.Expired != 2 ||
			!result.CanInvite ||
			result.BulkInvitationsAllowed {
			t.Fatalf("Incorrect Standard Talent Pool: %+v %v",
				result, err)
		}

		for _, actor := range []uint{2, 6, 8} {
			_, err := repo.GetCompanyTalentPoolIntelligence(
				ctx, 10, actor,
			)

			if !errors.Is(err, ErrForbidden) {
				t.Fatalf("Unauthorized Talent Pool access: %d %v",
					actor, err)
			}
		}
	})

	t.Run("10_capacity_repository_integration", func(t *testing.T) {
		fixture := &duoEffectiveFixture{
			conflicts: map[uint]bool{2: true},
		}

		start := time.Now().UTC().Add(48 * time.Hour)

		result, err := repo.GetCompanyWorkforceCapacity(
			ctx, 10, 1,
			fixture, fixture,
			start, start.Add(2*time.Hour), 3,
		)

		if err != nil ||
			result.ActiveMembers != 2 ||
			result.AvailableMembers != 1 ||
			result.CapacityShortfall != 2 ||
			result.SufficientCapacity {
			t.Fatalf("Incorrect capacity: %+v %v", result, err)
		}

		_, err = repo.GetCompanyWorkforceCapacity(
			ctx, 10, 2,
			fixture, fixture,
			start, start.Add(2*time.Hour), 2,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Capacity authorization failed: %v", err)
		}
	})
}
