package propertyprofiles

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

func TestPropertyReadinessLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_PROPERTY_READINESS_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("Property readiness acceptance database not configured")
	}

	parsed, err := url.Parse(dsn)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Unsafe acceptance database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 60*time.Second,
	)
	defer cancel()

	admin, err := sql.Open("postgres", dsn)

	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	var version int
	var dirty bool

	err = admin.QueryRowContext(ctx,
		"SELECT version,dirty FROM public.schema_migrations",
	).Scan(&version, &dirty)

	if err != nil || version != 74 || dirty {
		t.Fatalf("Unexpected migration state: %d %v %v",
			version, dirty, err)
	}

	schema := fmt.Sprintf(
		"property232_%d", time.Now().UnixNano(),
	)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		if _, err := admin.ExecContext(
			context.Background(),
			"DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("Fixture cleanup failed: %v", err)
		}
	}()

	params := parsed.Query()
	params.Set("search_path", schema)
	parsed.RawQuery = params.Encode()

	db, err := sql.Open("postgres", parsed.String())

	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)

	exec := func(query string, args ...any) {
		t.Helper()

		if _, err := db.ExecContext(ctx, query, args...); err != nil {
			t.Fatal(err)
		}
	}

	exec(`
        CREATE TABLE users (
            id BIGINT PRIMARY KEY,
            role TEXT NOT NULL,
            account_family TEXT NOT NULL,
            account_status TEXT NOT NULL
        );

        CREATE TABLE property_profiles (
            id BIGINT PRIMARY KEY,
            owner_user_id BIGINT NOT NULL,
            company_id BIGINT,
            name TEXT NOT NULL,
            property_type TEXT NOT NULL,
            property_purpose TEXT,
            cleaning_instructions TEXT,
            is_active BOOLEAN NOT NULL DEFAULT TRUE
        );

        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            property_id BIGINT,
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            hiring_company_id BIGINT,
            status TEXT NOT NULL,
            scheduled_at TIMESTAMPTZ,
            completed_at TIMESTAMPTZ,
            closed_at TIMESTAMPTZ,
            client_confirmed_completion BOOLEAN NOT NULL DEFAULT FALSE
        );

        CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            role_type TEXT NOT NULL,
            plan_type TEXT NOT NULL,
            subscription_tier TEXT NOT NULL,
            is_active BOOLEAN NOT NULL DEFAULT TRUE
        );

        CREATE TABLE user_subscriptions (
            id BIGINT PRIMARY KEY,
            user_id BIGINT NOT NULL,
            plan_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            current_period_end TIMESTAMPTZ NOT NULL,
            cancel_at TIMESTAMPTZ
        );

        INSERT INTO users VALUES
            (1,'client','business_client','active'),
            (2,'client','business_client','active'),
            (3,'client','household','active'),
            (4,'client','business_client','suspended'),
            (5,'client','business_client','active');

        INSERT INTO property_profiles VALUES
            (10,1,NULL,'Apartment A','flat',
                'rental_cleaning','Kitchen first',TRUE),
            (11,1,NULL,'Apartment B','flat',
                'airbnb_cleaning',NULL,TRUE),
            (12,1,NULL,'Office','office',
                'commercial_cleaning','Desks first',TRUE),
            (13,1,NULL,'Empty property','flat',
                NULL,NULL,TRUE),
            (20,2,NULL,'Other owner','flat',
                'rental_cleaning',NULL,TRUE),
            (30,1,NULL,'Archived property','flat',
                'rental_cleaning',NULL,FALSE),
            (40,1,100,'Workspace property','flat',
                'rental_cleaning',NULL,TRUE),
            (50,1,NULL,'Personal property','flat',
                'personal_cleaning',NULL,TRUE);

        INSERT INTO bookings (
            id,property_id,client_id,cleaner_id,
            hiring_company_id,status,scheduled_at,
            completed_at,closed_at,client_confirmed_completion
        ) VALUES
            (101,10,1,301,NULL,'confirmed',
                NOW()+INTERVAL '1 day',NULL,NULL,FALSE),
            (102,10,1,301,NULL,'confirmed',
                NOW()-INTERVAL '1 day',NULL,NULL,FALSE),
            (103,11,1,302,NULL,'pending',
                NOW()+INTERVAL '2 days',NULL,NULL,FALSE),
            (104,12,1,303,NULL,'in_progress',
                NOW()-INTERVAL '1 hour',NULL,NULL,FALSE),
            (105,10,1,301,NULL,'completed',
                NOW()-INTERVAL '2 days',NOW(),NULL,FALSE),
            (106,10,1,301,NULL,'closed',
                NOW()-INTERVAL '3 days',NOW(),NOW(),TRUE),
            (107,10,1,301,NULL,'confirmed',
                NULL,NULL,NULL,FALSE),
            (108,10,1,301,NULL,'cancelled',
                NOW(),NULL,NULL,FALSE),
            (109,10,2,301,NULL,'confirmed',
                NOW(),NULL,NULL,FALSE),
            (110,10,1,301,100,'confirmed',
                NOW(),NULL,NULL,FALSE),
            (111,20,2,301,NULL,'confirmed',
                NOW(),NULL,NULL,FALSE),
            (112,30,1,301,NULL,'confirmed',
                NOW(),NULL,NULL,FALSE),
            (113,40,1,301,NULL,'confirmed',
                NOW(),NULL,NULL,FALSE),
            (114,50,1,301,NULL,'confirmed',
                NOW(),NULL,NULL,FALSE);

        INSERT INTO subscription_plans VALUES
            (1,'client','business_client','standard',TRUE),
            (2,'client','business_client','premium',TRUE);

        INSERT INTO user_subscriptions VALUES
            (1,1,1,'active',NOW()+INTERVAL '30 days',NULL);
    `)

	repo := NewSQLRepository(db)

	t.Run("01_multi_property_dashboard", func(t *testing.T) {
		result, err := repo.GetPropertyReadinessDashboard(ctx, 1)

		if err != nil ||
			result.ActiveProperties != 4 ||
			len(result.Properties) != 4 ||
			result.PropertiesWithScheduledCleaning != 1 ||
			result.PropertiesAwaitingConfirmation != 1 ||
			result.PropertiesWithCleaningInProgress != 1 ||
			result.PropertiesWithoutActiveCleaning != 1 {
			t.Fatalf("Incorrect dashboard: %+v %v", result, err)
		}
	})

	t.Run("02_property_and_booking_isolation", func(t *testing.T) {
		result, err := repo.GetPropertyReadinessDashboard(ctx, 1)

		if err != nil {
			t.Fatal(err)
		}

		found := false

		for _, property := range result.Properties {
			if property.PropertyID == 10 {
				found = true

				if property.ConfirmedBookings != 3 ||
					property.CompletedBookings != 2 ||
					!property.HasCleaningInstructions ||
					property.LastConfirmedCompletion == nil ||
					property.NextScheduledCleaning == nil {
					t.Fatalf("Incorrect property aggregates: %+v", property)
				}
			}

			if property.PropertyID >= 20 {
				t.Fatalf("Unauthorized property returned: %+v", property)
			}
		}

		if !found {
			t.Fatal("Expected property missing")
		}
	})

	t.Run("03_account_family_and_status_privacy", func(t *testing.T) {
		for _, ownerID := range []uint{3, 4, 999} {
			_, err := repo.GetPropertyReadinessDashboard(ctx, ownerID)

			if !errors.Is(err, ErrPropertyNotFound) {
				t.Fatalf("Unauthorized dashboard: %d %v", ownerID, err)
			}

			_, err = repo.GetPropertyReadinessSchedule(ctx, ownerID)

			if !errors.Is(err, ErrPropertyNotFound) {
				t.Fatalf("Unauthorized schedule: %d %v", ownerID, err)
			}
		}
	})

	t.Run("04_outstanding_work_totals", func(t *testing.T) {
		result, err := repo.GetPropertyReadinessSchedule(ctx, 1)

		expected := PropertyOutstandingWork{
			AwaitingConfirmation:           1,
			UpcomingCleaning:               1,
			OverdueCleaning:                1,
			CleaningInProgress:             1,
			AwaitingCompletionConfirmation: 1,
			MissingSchedule:                1,
		}

		if err != nil ||
			result.Outstanding != expected ||
			len(result.Bookings) != 6 ||
			result.HasMore {
			t.Fatalf("Incorrect outstanding work: %+v %v", result, err)
		}
	})

	t.Run("05_schedule_priority_and_classification", func(t *testing.T) {
		result, err := repo.GetPropertyReadinessSchedule(ctx, 1)

		if err != nil {
			t.Fatal(err)
		}

		expected := []string{
			"overdue_cleaning",
			"cleaning_in_progress",
			"awaiting_completion_confirmation",
			"missing_schedule",
			"awaiting_confirmation",
			"upcoming_cleaning",
		}

		if len(result.Bookings) != len(expected) {
			t.Fatalf("Incorrect schedule length: %d",
				len(result.Bookings))
		}

		for i, status := range expected {
			if result.Bookings[i].AttentionStatus != status {
				t.Fatalf("Incorrect schedule priority: %+v",
					result.Bookings[i])
			}
		}
	})

	t.Run("06_empty_portfolio", func(t *testing.T) {
		dashboard, err := repo.GetPropertyReadinessDashboard(ctx, 5)

		if err != nil ||
			dashboard.ActiveProperties != 0 ||
			dashboard.Properties == nil {
			t.Fatalf("Incorrect empty dashboard: %+v %v",
				dashboard, err)
		}

		schedule, err := repo.GetPropertyReadinessSchedule(ctx, 5)

		if err != nil ||
			schedule.Bookings == nil ||
			len(schedule.Bookings) != 0 ||
			schedule.Outstanding != (PropertyOutstandingWork{}) {
			t.Fatalf("Incorrect empty schedule: %+v %v",
				schedule, err)
		}
	})

	t.Run("07_standard_business_client_entitlement", func(t *testing.T) {
		if err := repo.AuthorizePropertyReadinessAccess(ctx, 1); err != nil {
			t.Fatalf("Standard entitlement denied: %v", err)
		}
	})

	t.Run("08_premium_business_client_entitlement", func(t *testing.T) {
		exec("UPDATE user_subscriptions SET plan_id=2 WHERE id=1")

		if err := repo.AuthorizePropertyReadinessAccess(ctx, 1); err != nil {
			t.Fatalf("Premium entitlement denied: %v", err)
		}
	})

	t.Run("09_disabled_paid_plan_retains_entitlement", func(t *testing.T) {
		exec("UPDATE subscription_plans SET is_active=FALSE WHERE id=2")

		if err := repo.AuthorizePropertyReadinessAccess(ctx, 1); err != nil {
			t.Fatalf("Existing paid entitlement lost: %v", err)
		}
	})

	t.Run("10_actual_schema_compatibility", func(t *testing.T) {
		actual := NewSQLRepository(admin)

		_, err := actual.GetPropertyReadinessDashboard(ctx, 1)

		if err != nil && !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Actual dashboard schema incompatible: %v", err)
		}

		_, err = actual.GetPropertyReadinessSchedule(ctx, 1)

		if err != nil && !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Actual schedule schema incompatible: %v", err)
		}

		rows, err := admin.QueryContext(ctx, `
            SELECT
                p.id,p.name,p.property_type,p.property_purpose,
                LENGTH(BTRIM(COALESCE(p.cleaning_instructions,''))) > 0,
                COUNT(b.id) FILTER (WHERE b.status='pending'),
                MAX(COALESCE(b.closed_at,b.completed_at)) FILTER (
                    WHERE b.status IN ('completed','closed')
                      AND b.client_confirmed_completion=TRUE
                ),
                MIN(b.scheduled_at) FILTER (
                    WHERE b.status='confirmed'
                )
            FROM public.property_profiles p
            LEFT JOIN public.bookings b
              ON b.property_id=p.id
             AND b.client_id=p.owner_user_id
             AND b.hiring_company_id IS NULL
            WHERE p.owner_user_id=0
              AND p.company_id IS NULL
              AND p.is_active=TRUE
              AND (
                  p.property_purpose IN (
                      'rental_cleaning',
                      'airbnb_cleaning',
                      'commercial_cleaning'
                  )
                  OR p.property_purpose IS NULL
              )
            GROUP BY p.id,p.name,p.property_type,
                p.property_purpose,p.cleaning_instructions
        `)

		if err != nil {
			t.Fatalf("Actual property schema incompatible: %v", err)
		}

		rows.Close()

		rows, err = admin.QueryContext(ctx, `
            SELECT b.id,p.id,p.name,p.property_purpose,
                b.cleaner_id,b.status,b.scheduled_at,
                COALESCE(b.client_confirmed_completion,FALSE)
            FROM public.bookings b
            JOIN public.property_profiles p ON p.id=b.property_id
            WHERE p.owner_user_id=0
              AND b.client_id=0
              AND b.hiring_company_id IS NULL
              AND p.company_id IS NULL
              AND p.is_active=TRUE
              AND (
                  b.status IN ('pending','confirmed','in_progress')
                  OR (
                      b.status IN ('completed','closed')
                      AND NOT COALESCE(
                          b.client_confirmed_completion,FALSE
                      )
                  )
              )
            ORDER BY b.scheduled_at ASC NULLS LAST,b.id
            LIMIT 201
        `)

		if err != nil {
			t.Fatalf("Actual schedule schema incompatible: %v", err)
		}

		rows.Close()
	})
}
