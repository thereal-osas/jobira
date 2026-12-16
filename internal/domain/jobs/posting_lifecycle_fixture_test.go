package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func newPostingLifecycleRepository(
	t *testing.T,
) *SQLRepository {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_PUBLICATION_TEST") != "1" {
		t.Skip("live publication tests not enabled")
	}

	dsn := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")
	uri, err := url.Parse(dsn)

	if err != nil {
		t.Fatal(err)
	}

	if (uri.Hostname() != "localhost" &&
		uri.Hostname() != "127.0.0.1") ||
		uri.Port() != "5433" ||
		uri.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("tests require local Jobira database")
	}

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		admin.Close()
	})

	if err := admin.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var version int
	var dirty bool

	err = admin.QueryRowContext(ctx, `
        SELECT version, dirty
        FROM public.schema_migrations
    `).Scan(&version, &dirty)

	if err != nil || (version != 77 && version != 78) || dirty {
		t.Fatalf(
			"migration version=%d dirty=%v error=%v",
			version, dirty, err,
		)
	}

	schema := fmt.Sprintf(
		"posting_lifecycle_test_%d",
		time.Now().UnixNano(),
	)

	quoted := pq.QuoteIdentifier(schema)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+quoted,
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(
			context.Background(), 30*time.Second,
		)
		defer cancel()

		if _, err := admin.ExecContext(
			cleanup,
			"DROP SCHEMA "+quoted+" CASCADE",
		); err != nil {
			t.Error(err)
		}
	})

	query := uri.Query()
	query.Set("search_path", schema)
	uri.RawQuery = query.Encode()

	db, err := sql.Open("postgres", uri.String())
	if err != nil {
		t.Fatal(err)
	}

	db.SetMaxOpenConns(16)
	db.SetMaxIdleConns(4)

	t.Cleanup(func() {
		db.Close()
	})

	var currentSchema string

	err = db.QueryRowContext(
		ctx, "SELECT current_schema()",
	).Scan(&currentSchema)

	if err != nil || currentSchema != schema {
		t.Fatalf(
			"unsafe schema=%s error=%v",
			currentSchema, err,
		)
	}

	tables := []string{
		"jobs",
		"job_posting_payments",
		"user_daily_access",
		"user_usage",
	}

	for _, table := range tables {
		name := pq.QuoteIdentifier(table)

		statement := "CREATE TABLE " + name +
			" (LIKE public." + name +
			" INCLUDING ALL)"

		if _, err := db.ExecContext(
			ctx, statement,
		); err != nil {
			t.Fatal(err)
		}

		// Replace copied sequence defaults with
		// schema-local sequences to protect public data.
		sequence := pq.QuoteIdentifier(
			table + "_test_id_seq",
		)

		if _, err := db.ExecContext(
			ctx, "CREATE SEQUENCE "+sequence,
		); err != nil {
			t.Fatal(err)
		}

		statement = "ALTER TABLE " + name +
			" ALTER COLUMN id SET DEFAULT nextval('" +
			schema + "." + table +
			"_test_id_seq'::regclass)"

		if _, err := db.ExecContext(
			ctx, statement,
		); err != nil {
			t.Fatal(err)
		}
	}

	t.Logf("isolated test schema: %s", schema)

	return NewSQLRepository(db)
}
