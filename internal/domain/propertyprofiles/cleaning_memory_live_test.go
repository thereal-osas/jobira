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

func TestHouseholdCleaningMemoryLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_HOUSEHOLD_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("Household acceptance database not configured")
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
		"household231_%d", time.Now().UnixNano(),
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
            owner_user_id BIGINT NOT NULL REFERENCES users(id),
            company_id BIGINT,
            name TEXT NOT NULL,
            property_purpose TEXT,
            cleaning_instructions TEXT,
            access_instructions TEXT,
            is_active BOOLEAN NOT NULL DEFAULT TRUE,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        );

        CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            job_id BIGINT NOT NULL,
            property_id BIGINT REFERENCES property_profiles(id),
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            provider_company_id BIGINT,
            hiring_company_id BIGINT,
            status TEXT NOT NULL,
            scheduled_at TIMESTAMPTZ,
            completed_at TIMESTAMPTZ,
            closed_at TIMESTAMPTZ,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            client_confirmed_completion BOOLEAN NOT NULL DEFAULT FALSE,
            client_rating INTEGER,
            client_would_hire_again BOOLEAN
        );

        INSERT INTO users VALUES
            (1,'client','household','active'),
            (2,'client','household','active'),
            (3,'client','business_client','active'),
            (4,'client','household','suspended');

        INSERT INTO property_profiles (
            id,owner_user_id,company_id,name,
            property_purpose,cleaning_instructions,
            access_instructions,is_active
        ) VALUES
            (10,1,NULL,'Home','personal_cleaning',
                'Kitchen first','private-access-code',TRUE),
            (11,1,NULL,'Second home',NULL,NULL,NULL,TRUE),
            (20,2,NULL,'Other home','personal_cleaning',
                'Other preferences',NULL,TRUE),
            (30,3,NULL,'Business','rental_cleaning',NULL,NULL,TRUE),
            (40,4,NULL,'Suspended owner','personal_cleaning',NULL,NULL,TRUE),
            (50,1,NULL,'Archived','personal_cleaning',NULL,NULL,FALSE),
            (60,1,100,'Workspace property','personal_cleaning',NULL,NULL,TRUE);

        INSERT INTO bookings (
            id,job_id,property_id,client_id,cleaner_id,
            provider_company_id,hiring_company_id,status,
            completed_at,closed_at,
            client_confirmed_completion,client_rating,
            client_would_hire_again
        ) VALUES
            (101,201,10,1,301,NULL,NULL,'closed',
                NOW(),NOW(),TRUE,5,TRUE),
            (102,202,10,1,302,100,NULL,'completed',
                NOW()-INTERVAL '1 day',NULL,FALSE,NULL,NULL),
            (103,203,10,1,301,NULL,NULL,'pending',
                NULL,NULL,FALSE,NULL,NULL),
            (104,204,10,2,301,NULL,NULL,'closed',
                NOW(),NOW(),TRUE,5,TRUE),
            (105,205,10,1,301,NULL,100,'closed',
                NOW(),NOW(),TRUE,5,TRUE),
            (106,206,20,2,301,NULL,NULL,'closed',
                NOW(),NOW(),TRUE,5,TRUE);
    `)

	repo := NewSQLRepository(db)

	t.Run("01_owner_memory_retrieval", func(t *testing.T) {
		result, err := repo.GetPropertyCleaningMemory(ctx, 1, 10)

		if err != nil ||
			result.PropertyID != 10 ||
			result.CleaningInstructions != "Kitchen first" {
			t.Fatalf("Incorrect memory: %+v %v", result, err)
		}
	})

	t.Run("02_preference_persistence", func(t *testing.T) {
		_, err := repo.UpdateCleaningPreferences(
			ctx, 1, 10, CleaningPreferenceRequest{
				CleaningInstructions: " Bathroom first ",
			},
		)
		if err != nil {
			t.Fatal(err)
		}

		result, err := repo.GetPropertyCleaningMemory(ctx, 1, 10)

		if err != nil ||
			result.CleaningInstructions != "Bathroom first" {
			t.Fatalf("Preferences not persisted: %+v %v", result, err)
		}

		var access string
		err = db.QueryRowContext(ctx,
			"SELECT access_instructions FROM property_profiles WHERE id=10",
		).Scan(&access)

		if err != nil || access != "private-access-code" {
			t.Fatal("Access instructions unexpectedly modified")
		}
	})

	t.Run("03_cross_owner_privacy", func(t *testing.T) {
		_, err := repo.GetPropertyCleaningMemory(ctx, 2, 10)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized read: %v", err)
		}

		_, err = repo.UpdateCleaningPreferences(
			ctx, 2, 10, CleaningPreferenceRequest{
				CleaningInstructions: "Unauthorized change",
			},
		)

		if !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Unauthorized update: %v", err)
		}
	})

	t.Run("04_family_status_and_workspace_denial", func(t *testing.T) {
		for _, ids := range [][2]uint{
			{3, 30}, {4, 40}, {1, 50}, {1, 60},
		} {
			_, err := repo.GetPropertyCleaningMemory(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrPropertyNotFound) {
				t.Fatalf("Unauthorized property: %v %v", ids, err)
			}

			_, err = repo.UpdateCleaningPreferences(
				ctx, ids[0], ids[1], CleaningPreferenceRequest{},
			)

			if !errors.Is(err, ErrPropertyNotFound) {
				t.Fatalf("Unauthorized mutation: %v %v", ids, err)
			}
		}
	})

	t.Run("05_completed_history_and_isolation", func(t *testing.T) {
		result, err := repo.GetPropertyCleaningHistory(ctx, 1, 10)

		if err != nil ||
			len(result.Bookings) != 2 ||
			result.Bookings[0].BookingID != 101 ||
			result.Bookings[1].BookingID != 102 ||
			result.LatestRepeatBookingID == nil ||
			*result.LatestRepeatBookingID != 101 ||
			result.Bookings[1].ProviderCompanyID == nil ||
			*result.Bookings[1].ProviderCompanyID != 100 {
			t.Fatalf("Incorrect history: %+v %v", result, err)
		}
	})

	t.Run("06_empty_history_and_legacy_property", func(t *testing.T) {
		result, err := repo.GetPropertyCleaningHistory(ctx, 1, 11)

		if err != nil ||
			result.Bookings == nil ||
			len(result.Bookings) != 0 ||
			result.LatestRepeatBookingID != nil {
			t.Fatalf("Incorrect empty history: %+v %v", result, err)
		}
	})

	t.Run("07_repeat_preparation_current_preferences", func(t *testing.T) {
		result, err := repo.PreparePropertyRepeatBooking(
			ctx, 1, 10, 101,
		)

		if err != nil ||
			result.CurrentCleaningInstructions != "Bathroom first" ||
			result.OriginalBookingID != 101 ||
			result.CleanerID != 301 ||
			!result.RequiresAvailabilityConfirmation ||
			result.BookingRequestPath !=
				"/repeat-bookings/bookings/101/book-again" {
			t.Fatalf("Incorrect preparation: %+v %v", result, err)
		}
	})

	t.Run("08_repeat_booking_privacy_and_status", func(t *testing.T) {
		for _, ids := range [][3]uint{
			{2, 10, 101},
			{1, 11, 101},
			{1, 10, 103},
			{1, 10, 104},
			{1, 10, 105},
			{1, 10, 106},
		} {
			_, err := repo.PreparePropertyRepeatBooking(
				ctx, ids[0], ids[1], ids[2],
			)

			if !errors.Is(err, ErrPropertyNotFound) {
				t.Fatalf("Invalid repeat candidate: %v %v", ids, err)
			}
		}
	})

	t.Run("09_explicit_preference_clear", func(t *testing.T) {
		result, err := repo.UpdateCleaningPreferences(
			ctx, 1, 10, CleaningPreferenceRequest{},
		)

		if err != nil || result.CleaningInstructions != "" {
			t.Fatalf("Clear failed: %+v %v", result, err)
		}

		var stored sql.NullString

		err = db.QueryRowContext(ctx,
			"SELECT cleaning_instructions FROM property_profiles WHERE id=10",
		).Scan(&stored)

		if err != nil || stored.Valid {
			t.Fatalf("Expected NULL preferences: %+v %v", stored, err)
		}
	})

	t.Run("10_actual_schema_compatibility", func(t *testing.T) {
		actual := NewSQLRepository(admin)

		_, err := actual.GetPropertyCleaningMemory(ctx, 1, 1)

		if err != nil && !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Actual memory schema incompatible: %v", err)
		}

		_, err = actual.PreparePropertyRepeatBooking(ctx, 1, 1, 1)

		if err != nil && !errors.Is(err, ErrPropertyNotFound) {
			t.Fatalf("Actual repeat schema incompatible: %v", err)
		}

		rows, err := admin.QueryContext(ctx, `
            SELECT id,job_id,cleaner_id,provider_company_id,
                status,scheduled_at,completed_at,closed_at,
                client_confirmed_completion,client_rating,
                client_would_hire_again
            FROM public.bookings
            WHERE property_id=0
              AND client_id=0
              AND hiring_company_id IS NULL
              AND status IN ('completed','closed')
            ORDER BY COALESCE(
                closed_at,completed_at,scheduled_at,created_at
            ) DESC,id DESC
            LIMIT 100
        `)

		if err != nil {
			t.Fatalf("Actual booking schema incompatible: %v", err)
		}

		rows.Close()
	})
}
