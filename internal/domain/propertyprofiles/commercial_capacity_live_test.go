package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLiveCommercialPropertyLifecycle(t *testing.T) {
	raw := os.Getenv("JOBIRA_TEST_DATABASE_URL")

	u, err := url.Parse(raw)

	if err != nil || u == nil ||
		(u.Scheme != "postgres" && u.Scheme != "postgresql") ||
		(u.Hostname() != "localhost" &&
			u.Hostname() != "127.0.0.1") ||
		u.Port() != "5433" ||
		(u.Path != "/jobira_test" && u.Path != "/jobira_talent_test_20261212182541") {
		t.Fatal("only local jobira_test database permitted")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(),
		90*time.Second,
	)

	defer cancel()

	admin, err := sql.Open("postgres", raw)

	if err != nil {
		t.Fatal(err)
	}

	defer admin.Close()

	var database string

	if err := admin.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" && database != "jobira_talent_test_20261212182541" {
		t.Fatal("unexpected database")
	}

	schema := fmt.Sprintf(
		"property_capacity_%d",
		time.Now().UnixNano(),
	)

	if _, err := admin.ExecContext(
		ctx,
		"CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(),
			15*time.Second,
		)

		defer stop()

		if _, err := admin.ExecContext(
			cleanup,
			"DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("schema cleanup failed: %v", err)
		}
	}()

	q := u.Query()
	q.Set("search_path", schema)
	u.RawQuery = q.Encode()

	db, err := sql.Open("postgres", u.String())

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	db.SetMaxOpenConns(12)

	statements := []string{
		`CREATE TABLE platform_access_settings
            (LIKE public.platform_access_settings INCLUDING ALL)`,
		`CREATE TABLE users (
            id BIGINT PRIMARY KEY,
            role TEXT NOT NULL,
            account_family TEXT NOT NULL,
            account_status TEXT NOT NULL
        )`,
		`CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            plan_type TEXT NOT NULL,
            role_type TEXT NOT NULL DEFAULT 'client',
            billing_interval TEXT NOT NULL DEFAULT 'monthly',
            subscription_tier TEXT NOT NULL,
            is_active BOOLEAN NOT NULL DEFAULT TRUE
        )`,
		`CREATE TABLE user_subscriptions (
            user_id BIGINT PRIMARY KEY REFERENCES users(id),
            plan_id BIGINT NOT NULL REFERENCES subscription_plans(id),
            status TEXT NOT NULL,
            current_period_end TIMESTAMPTZ NOT NULL,
            cancel_at TIMESTAMPTZ,
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )`,
		`CREATE TABLE companies (
            id BIGINT PRIMARY KEY,
            owner_id BIGINT NOT NULL REFERENCES users(id)
        )`,
		`CREATE TABLE property_profiles (
            id BIGSERIAL PRIMARY KEY,
            owner_user_id BIGINT NOT NULL REFERENCES users(id),
            company_id BIGINT REFERENCES companies(id),
            name TEXT NOT NULL,
            property_type TEXT NOT NULL,
            property_purpose TEXT,
            address_line_1 TEXT NOT NULL,
            address_line_2 TEXT,
            city TEXT NOT NULL,
            postcode TEXT NOT NULL,
            bedrooms INTEGER,
            bathrooms INTEGER,
            access_instructions TEXT,
            cleaning_instructions TEXT,
            is_active BOOLEAN NOT NULL DEFAULT TRUE,
            created_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
        )`,
		`INSERT INTO subscription_plans
            (id, plan_type, subscription_tier)
         VALUES
            (1, 'household', 'standard'),
            (2, 'household', 'premium'),
            (3, 'business_client', 'standard'),
            (4, 'business_client', 'premium')`,
	}

	for _, statement := range statements {
		if _, err := db.ExecContext(
			ctx, statement,
		); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewSQLRepository(db)

	seed := func(
		t *testing.T,
		id uint,
		family string,
		plan uint,
	) {
		t.Helper()

		_, err := db.ExecContext(ctx, `
            INSERT INTO users
                (id, role, account_family, account_status)
            VALUES ($1, 'client', $2, 'active')
        `, id, family)

		if err != nil {
			t.Fatal(err)
		}

		if plan != 0 {
			_, err = db.ExecContext(ctx, `
                INSERT INTO user_subscriptions
                    (user_id, plan_id, status, current_period_end)
                VALUES ($1, $2, 'active', NOW() + INTERVAL '30 days')
            `, id, plan)

			if err != nil {
				t.Fatal(err)
			}
		}
	}

	create := func(
		id uint,
		purpose string,
	) (*Property, error) {
		p := &Property{
			OwnerUserID:     id,
			Name:            "Capacity test property",
			PropertyType:    "house",
			PropertyPurpose: purpose,
			AddressLine1:    "Test address",
			City:            "London",
			Postcode:        "E1 1AA",
		}

		return p, repo.Create(ctx, p)
	}

	count := func(
		t *testing.T,
		id uint,
		activeOnly bool,
	) int {
		t.Helper()

		var total int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM property_profiles
            WHERE owner_user_id = $1
              AND ($2 = FALSE OR is_active = TRUE)
        `, id, activeOnly).Scan(&total)

		if err != nil {
			t.Fatal(err)
		}

		return total
	}

	concurrent := func(
		t *testing.T,
		id uint,
		purpose string,
		attempts int,
		expected int,
	) {
		t.Helper()

		start := make(chan struct{})
		results := make(chan error, attempts)

		var wg sync.WaitGroup

		for i := 0; i < attempts; i++ {
			wg.Add(1)

			go func() {
				defer wg.Done()

				<-start

				_, err := create(id, purpose)
				results <- err
			}()
		}

		close(start)
		wg.Wait()
		close(results)

		success := 0
		rejected := 0

		for err := range results {
			switch {
			case err == nil:
				success++
			case errors.Is(err, ErrPropertyLimitReached):
				rejected++
			default:
				t.Errorf("unexpected creation error: %v", err)
			}
		}

		if success != expected ||
			rejected != attempts-expected {
			t.Fatalf(
				"success=%d rejected=%d expected=%d/%d",
				success,
				rejected,
				expected,
				attempts-expected,
			)
		}

		if actual := count(t, id, true); actual != expected {
			t.Fatalf(
				"active properties=%d expected=%d",
				actual,
				expected,
			)
		}
	}

	t.Run("household_free_concurrency", func(t *testing.T) {
		seed(t, 101, "household", 0)

		concurrent(
			t, 101, "personal_cleaning", 8, 1,
		)
	})

	t.Run("business_free_concurrency", func(t *testing.T) {
		seed(t, 102, "business_client", 0)

		concurrent(
			t, 102, "rental_cleaning", 8, 1,
		)
	})

	t.Run("household_premium_concurrency", func(t *testing.T) {
		seed(t, 103, "household", 2)

		concurrent(
			t, 103, "personal_cleaning", 8, 2,
		)
	})

	t.Run("business_standard_concurrency", func(t *testing.T) {
		seed(t, 104, "business_client", 3)

		concurrent(
			t, 104, "rental_cleaning", 10, 5,
		)
	})

	t.Run("business_premium_concurrency", func(t *testing.T) {
		seed(t, 105, "business_client", 4)

		concurrent(
			t, 105, "rental_cleaning", 12, 10,
		)
	})

	t.Run("archive_releases_capacity", func(t *testing.T) {
		seed(t, 106, "household", 0)

		p, err := create(106, "personal_cleaning")

		if err != nil {
			t.Fatal(err)
		}

		if err := repo.Archive(
			ctx, 106, p.ID,
		); err != nil {
			t.Fatal(err)
		}

		if _, err := create(
			106, "personal_cleaning",
		); err != nil {
			t.Fatal(err)
		}

		if count(t, 106, true) != 1 ||
			count(t, 106, false) != 2 {
			t.Fatal("archive history or capacity incorrect")
		}
	})

	t.Run("downgrade_preserves_existing_properties", func(t *testing.T) {
		seed(t, 107, "household", 2)

		concurrent(
			t, 107, "personal_cleaning", 2, 2,
		)

		_, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET plan_id = 1
            WHERE user_id = 107
        `)

		if err != nil {
			t.Fatal(err)
		}

		_, err = create(107, "personal_cleaning")

		if !errors.Is(err, ErrPropertyLimitReached) {
			t.Fatalf("downgrade capacity bypass: %v", err)
		}

		if count(t, 107, true) != 2 {
			t.Fatal("existing properties were modified")
		}
	})

	t.Run("expired_subscription_reverts_to_free", func(t *testing.T) {
		seed(t, 108, "business_client", 4)

		_, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET current_period_end = NOW() - INTERVAL '1 day'
            WHERE user_id = 108
        `)

		if err != nil {
			t.Fatal(err)
		}

		concurrent(
			t, 108, "rental_cleaning", 5, 1,
		)
	})

	t.Run("scheduled_cancellation_retains_paid_capacity", func(t *testing.T) {
		seed(t, 109, "household", 2)

		_, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET cancel_at = current_period_end
            WHERE user_id = 109
        `)

		if err != nil {
			t.Fatal(err)
		}

		concurrent(
			t, 109, "personal_cleaning", 4, 2,
		)
	})

	t.Run("effective_cancellation_reverts_to_free", func(t *testing.T) {
		seed(t, 110, "household", 2)

		_, err := db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET cancel_at = NOW() - INTERVAL '1 minute'
            WHERE user_id = 110
        `)

		if err != nil {
			t.Fatal(err)
		}

		concurrent(
			t, 110, "personal_cleaning", 4, 1,
		)
	})
}
