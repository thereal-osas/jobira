package accountclosure

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestIntegration_ProtectedTalentPoolClosure(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Dedicated test database not configured")
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}

	if (u.Hostname() != "localhost" &&
		u.Hostname() != "127.0.0.1") ||
		u.Port() != "5433" ||
		u.Path != "/jobira_test" {
		t.Fatal("Unsafe database")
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

	var database string
	var version int
	var dirty bool

	err = admin.QueryRowContext(ctx, `
        SELECT current_database(),version,dirty
        FROM public.schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		database != "jobira_test" ||
		version != 74 || dirty {
		t.Fatalf(
			"Unsafe database state: %s %d %v %v",
			database, version, dirty, err,
		)
	}

	schema := fmt.Sprintf(
		"closure_repo_test_%d",
		time.Now().UnixNano(),
	)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 15*time.Second,
		)
		defer stop()

		if _, err := admin.ExecContext(
			cleanup,
			"DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("Fixture cleanup failed: %v", err)
		}
	}()

	q := u.Query()
	q.Set("search_path", schema+",pg_catalog")
	u.RawQuery = q.Encode()

	db, err := sql.Open("postgres", u.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	db.SetMaxOpenConns(1)

	exec := func(query string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, query); err != nil {
			t.Fatal(err)
		}
	}

	exec(`
        CREATE TABLE users (
                id BIGINT PRIMARY KEY,
                role TEXT NOT NULL DEFAULT 'cleaner',
                account_family TEXT NOT NULL DEFAULT 'solo',
            account_status TEXT NOT NULL DEFAULT 'active',
            updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
            CONSTRAINT users_valid_account_status
                CHECK (
                    account_status IN ('active','suspended')
                )
        );

        CREATE TABLE companies (
            id BIGINT PRIMARY KEY,
            owner_id BIGINT NOT NULL REFERENCES users(id)
        );

        INSERT INTO users(id)
        VALUES (10),(20),(30),(40),(50),(60),(70),(80);

        INSERT INTO companies(id,owner_id)
        VALUES (100,10),(200,50);

            UPDATE users
            SET role='company', account_family='company'
            WHERE id IN (10,50);

        CREATE TABLE company_members (
            company_id BIGINT REFERENCES companies(id),
            user_id BIGINT REFERENCES users(id),
            PRIMARY KEY(company_id,user_id)
        );

        INSERT INTO company_members
        VALUES (100,80);
    `)

	apply := func(path string) {
		t.Helper()

		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}

		boundary := regexp.MustCompile(
			`(?m)^[ \t]*(BEGIN|COMMIT);[ \t]*\r?$`,
		)

		exec(boundary.ReplaceAllString(
			string(data), "",
		))
	}

	apply("../../../migrations/000070_company_talent_pool.up.sql")
	apply("../../../migrations/000079_protected_account_closure.up.sql")

	exec(`
        INSERT INTO company_talent_pool(
            id,company_id,cleaner_id,invited_by,status,
            responded_at
        )
        VALUES
            (1,100,20,10,'pending',NULL),
            (2,100,30,10,'accepted',NOW()),
            (3,200,20,50,'pending',NULL),
            (4,200,40,50,'accepted',NOW()),
            (5,200,60,50,'pending',NULL),
            (6,100,70,10,'pending',NULL);

        CREATE TABLE historical_bookings (
            id BIGINT PRIMARY KEY,
            talent_pool_entry_id BIGINT NOT NULL
                REFERENCES company_talent_pool(id)
                ON DELETE RESTRICT,
            amount_pence INTEGER NOT NULL
        );

        INSERT INTO historical_bookings
        VALUES (1000,2,60000);
    `)

	repo := NewSQLRepository(db)

	assertCount := func(
		t *testing.T,
		query string,
		expected int,
	) {
		t.Helper()

		var actual int

		if err := db.QueryRowContext(
			ctx, query,
		).Scan(&actual); err != nil {
			t.Fatal(err)
		}

		if actual != expected {
			t.Fatalf(
				"count=%d expected=%d",
				actual, expected,
			)
		}
	}

	if !t.Run("company_owner_closure", func(t *testing.T) {
		state, err := repo.Request(ctx, 10)

		if err != nil || state != StateClosing {
			t.Fatalf("state=%s error=%v", state, err)
		}

		assertCount(t, `
            SELECT COUNT(*) FROM users
            WHERE id=10 AND account_status='closing'
        `, 1)
	}) {
		return
	}

	t.Run("company_pending_invitations_withdrawn", func(t *testing.T) {
		assertCount(t, `
            SELECT COUNT(*) FROM company_talent_pool
            WHERE id IN (1,6)
              AND status='withdrawn'
              AND ended_by=10
              AND ended_at IS NOT NULL
        `, 2)
	})

	t.Run("accepted_relationship_preserved", func(t *testing.T) {
		assertCount(t, `
            SELECT COUNT(*) FROM company_talent_pool
            WHERE id=2
              AND status='accepted'
              AND ended_at IS NULL
        `, 1)
	})

	t.Run("historical_booking_preserved", func(t *testing.T) {
		assertCount(t, `
            SELECT COUNT(*) FROM historical_bookings
            WHERE id=1000
              AND talent_pool_entry_id=2
              AND amount_pence=60000
        `, 1)
	})

	t.Run("independent_employee_unaffected", func(t *testing.T) {
		assertCount(t, `
            SELECT COUNT(*)
            FROM users u
            JOIN company_members cm ON cm.user_id=u.id
            WHERE u.id=80
              AND u.account_status='active'
              AND cm.company_id=100
        `, 1)
	})

	t.Run("cleaner_closure_withdraws_pending", func(t *testing.T) {
		state, err := repo.Request(ctx, 20)

		if err != nil || state != StateClosing {
			t.Fatalf("state=%s error=%v", state, err)
		}

		assertCount(t, `
            SELECT COUNT(*) FROM company_talent_pool
            WHERE id=3
              AND status='withdrawn'
              AND ended_by=20
        `, 1)
	})

	t.Run("unrelated_relationships_unaffected", func(t *testing.T) {
		assertCount(t, `
            SELECT COUNT(*) FROM company_talent_pool
            WHERE (id=4 AND status='accepted')
               OR (id=5 AND status='pending')
        `, 2)
	})

	t.Run("repeat_request_preserves_timestamp", func(t *testing.T) {
		var before, after time.Time

		if err := db.QueryRowContext(ctx, `
            SELECT closure_requested_at
            FROM users WHERE id=10
        `).Scan(&before); err != nil {
			t.Fatal(err)
		}

		state, err := repo.Request(ctx, 10)

		if err != nil || state != StateClosing {
			t.Fatalf("state=%s error=%v", state, err)
		}

		if err := db.QueryRowContext(ctx, `
            SELECT closure_requested_at
            FROM users WHERE id=10
        `).Scan(&after); err != nil {
			t.Fatal(err)
		}

		if !before.Equal(after) {
			t.Fatal("Closure timestamp changed")
		}
	})

	t.Run("withdrawal_failure_rolls_back_account", func(t *testing.T) {
		exec(`
            CREATE FUNCTION reject_fixture_withdrawal()
            RETURNS trigger LANGUAGE plpgsql AS $$
            BEGIN
                IF NEW.id=5 AND NEW.status='withdrawn' THEN
                    RAISE EXCEPTION 'Injected withdrawal failure';
                END IF;
                RETURN NEW;
            END;
            $$;

            CREATE TRIGGER reject_fixture_withdrawal
            BEFORE UPDATE ON company_talent_pool
            FOR EACH ROW
            EXECUTE FUNCTION reject_fixture_withdrawal();
        `)

		_, err := repo.Request(ctx, 60)
		if err == nil {
			t.Fatal("Expected withdrawal failure")
		}

		assertCount(t, `
            SELECT COUNT(*) FROM users
            WHERE id=60
              AND account_status='active'
              AND closure_requested_at IS NULL
        `, 1)

		assertCount(t, `
            SELECT COUNT(*) FROM company_talent_pool
            WHERE id=5 AND status='pending'
        `, 1)
	})
}
