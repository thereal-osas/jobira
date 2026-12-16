package bookings

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/bookingsecurity"
)

func TestClosureParticipantLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TALENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Isolated live database not configured")
	}

	u, err := url.Parse(dsn)
	if err != nil || u.Hostname() != "localhost" ||
		u.Port() != "5433" ||
		u.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("Unsafe isolated database target")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	conn, err := db.Conn(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	var database string
	if err := conn.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_talent_test_20261212182541" {
		t.Fatal("Unexpected database identity")
	}

	_, err = conn.ExecContext(ctx, `
        CREATE TEMP TABLE users (
            id BIGINT PRIMARY KEY,
            account_status TEXT NOT NULL
        );
        INSERT INTO users VALUES
            (1, 'active'),
            (2, 'active'),
            (3, 'closing'),
            (4, 'closed'),
            (5, 'suspended');
    `)
	if err != nil {
		t.Fatal(err)
	}

	defer conn.ExecContext(
		context.Background(),
		"DROP TABLE IF EXISTS pg_temp.users",
	)

	cases := []struct {
		name    string
		client  uint
		cleaner uint
		denied  bool
	}{
		{"01_active_participants", 1, 2, false},
		{"02_closing_client", 3, 2, true},
		{"03_closing_cleaner", 1, 3, true},
		{"04_closed_participant", 1, 4, true},
		{"05_suspended_participant", 1, 5, true},
		{"06_missing_participant", 1, 99, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := conn.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			err = bookingsecurity.LockBookingUsers(
				ctx, tx, tc.client, tc.cleaner,
			)

			if tc.denied {
				if !errors.Is(err, bookingsecurity.ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}
				return
			}

			if err != nil {
				t.Fatal(err)
			}

			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
