package favorites

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"

	_ "github.com/lib/pq"
)

func TestIntegration_TalentPoolProvenanceProtection(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TALENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("isolated database configuration required")
	}

	u, err := url.Parse(dsn)
	if err != nil ||
		(u.Hostname() != "localhost" && u.Hostname() != "127.0.0.1") ||
		u.Port() != "5433" ||
		u.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("unsafe provenance database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	var database string
	var version int
	var dirty bool

	err = tx.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM public.schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		database != "jobira_talent_test_20261212182541" ||
		version != 78 || dirty {
		t.Fatalf("unsafe migration state: %v", err)
	}

	for _, table := range []string{
		"applications",
		"job_invitations",
	} {
		table := table

		t.Run(table+"_provenance_column", func(t *testing.T) {
			var exists bool

			err := tx.QueryRowContext(ctx, `
                SELECT EXISTS (
                    SELECT 1
                    FROM information_schema.columns
                    WHERE table_schema = 'public'
                      AND table_name = $1
                      AND column_name = 'talent_pool_entry_id'
                      AND data_type = 'bigint'
                      AND is_nullable = 'YES'
                )
            `, table).Scan(&exists)

			if err != nil || !exists {
				t.Fatalf("missing provenance column: %v", err)
			}
		})

		t.Run(table+"_restrictive_foreign_key", func(t *testing.T) {
			var exists bool

			err := tx.QueryRowContext(ctx, `
                SELECT EXISTS (
                    SELECT 1
                    FROM pg_constraint c
                    JOIN pg_attribute a
                      ON a.attrelid = c.conrelid
                     AND a.attnum = ANY(c.conkey)
                    WHERE c.conrelid =
                        to_regclass('public.' || $1)
                      AND c.confrelid =
                        'public.company_talent_pool'::regclass
                      AND c.contype = 'f'
                      AND c.confdeltype = 'r'
                      AND c.convalidated
                      AND a.attname = 'talent_pool_entry_id'
                )
            `, table).Scan(&exists)

			if err != nil || !exists {
				t.Fatalf("restrictive provenance FK missing: %v", err)
			}
		})

		t.Run(table+"_immutable_trigger", func(t *testing.T) {
			var exists bool

			err := tx.QueryRowContext(ctx, `
                SELECT EXISTS (
                    SELECT 1
                    FROM pg_trigger g
                    WHERE g.tgrelid =
                        to_regclass('public.' || $1)
                      AND NOT g.tgisinternal
                      AND g.tgenabled IN ('O', 'A')
                      AND (g.tgtype::integer & 16) = 16
                      AND (
                          pg_get_triggerdef(g.oid)
                              ILIKE '%talent_pool%'
                          OR pg_get_functiondef(g.tgfoid)
                              ILIKE '%talent_pool_entry_id%'
                      )
                )
            `, table).Scan(&exists)

			if err != nil || !exists {
				t.Fatalf("provenance trigger missing: %v", err)
			}
		})

		t.Run(table+"_provenance_index", func(t *testing.T) {
			var exists bool

			err := tx.QueryRowContext(ctx, `
                SELECT EXISTS (
                    SELECT 1
                    FROM pg_index i
                    JOIN pg_attribute a
                      ON a.attrelid = i.indrelid
                     AND a.attnum = ANY(i.indkey)
                    WHERE i.indrelid =
                        to_regclass('public.' || $1)
                      AND i.indisvalid
                      AND i.indisready
                      AND a.attname = 'talent_pool_entry_id'
                )
            `, table).Scan(&exists)

			if err != nil || !exists {
				t.Fatalf("provenance index missing: %v", err)
			}
		})
	}

	t.Run("relationship_identity_preserved", func(t *testing.T) {
		var exists bool

		err := tx.QueryRowContext(ctx, `
            SELECT EXISTS (
                SELECT 1
                FROM pg_constraint
                WHERE conrelid =
                    'public.company_talent_pool'::regclass
                  AND contype = 'p'
                  AND convalidated
            )
        `).Scan(&exists)

		if err != nil || !exists {
			t.Fatalf("relationship identity missing: %v", err)
		}
	})
}
