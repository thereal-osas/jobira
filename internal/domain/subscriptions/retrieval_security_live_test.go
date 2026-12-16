package subscriptions

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func newLiveSubscriptionRetrievalDB(t *testing.T) *sql.DB {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_SUBSCRIPTION_TEST") != "1" {
		t.Skip("live subscription test disabled")
	}

	dsn := os.Getenv("DATABASE_URL")
	parsed, err := url.Parse(dsn)

	if err != nil {
		t.Fatal("invalid database URL")
	}

	if (parsed.Hostname() != "localhost" &&
		parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("only isolated Jobira acceptance database permitted")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	var database string

	if err := db.QueryRow(
		"SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_talent_test_20261212182541" {
		t.Fatal("unexpected database")
	}

	return db
}

func TestLiveSubscriptionRetrievalSchema(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)

	var version int
	var dirty bool

	err := db.QueryRow(
		"SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty)

	if err != nil {
		t.Fatal(err)
	}

	if version < 41 || dirty {
		t.Fatal("unexpected migration state")
	}

	var count int

	err = db.QueryRow(`
        SELECT COUNT(*)
        FROM information_schema.columns
        WHERE table_schema = 'public'
          AND table_name = 'user_subscriptions'
          AND column_name IN (
            'id',
            'user_id',
            'plan_id',
            'status',
            'trial_started_at',
            'trial_ends_at',
            'current_period_start',
            'current_period_end',
 'cancel_at',
            'created_at',
            'updated_at'
          )
    `).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 11 {
		t.Fatalf("expected 11 columns, got %d", count)
	}
}

func TestLiveSubscriptionRetrievalExisting(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)

	ctx, cancel := context.WithTimeout(
		context.Background(), 15*time.Second,
	)
	defer cancel()

	var userID uint
	var subscriptionID uint
	var status string

	err := db.QueryRowContext(ctx, `
        SELECT user_id, id, status
        FROM user_subscriptions
        ORDER BY id
        LIMIT 1
    `).Scan(&userID, &subscriptionID, &status)

	if err != nil {
		t.Fatal(err)
	}

	result, err := repo.GetByUserID(ctx, userID)
	if err != nil {
		t.Fatal(err)
	}

	if result == nil ||
		result.ID != subscriptionID ||
		result.UserID != userID ||
		result.Status != status {
		t.Fatal("subscription retrieval mismatch")
	}
}

func TestLiveSubscriptionRetrievalAllRecords(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)

	ctx, cancel := context.WithTimeout(
		context.Background(), 15*time.Second,
	)
	defer cancel()

	rows, err := db.QueryContext(ctx, `
        SELECT user_id
        FROM user_subscriptions
        ORDER BY id
    `)

	if err != nil {
		t.Fatal(err)
	}

	var users []uint

	for rows.Next() {
		var userID uint

		if err := rows.Scan(&userID); err != nil {
			rows.Close()
			t.Fatal(err)
		}

		users = append(users, userID)
	}

	if err := rows.Err(); err != nil {
		rows.Close()
		t.Fatal(err)
	}

	rows.Close()

	if len(users) == 0 {
		t.Fatal("no subscription records available")
	}

	for _, userID := range users {
		result, err := repo.GetByUserID(ctx, userID)

		if err != nil {
			t.Fatalf("user %d: %v", userID, err)
		}

		if result == nil || result.UserID != userID {
			t.Fatal("subscription ownership mismatch")
		}
	}

	t.Logf("verified %d subscription records", len(users))
}

func TestLiveSubscriptionRetrievalMissing(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)

	var userID uint

	err := db.QueryRow(`
        SELECT COALESCE(MAX(id), 0) + 1
        FROM users
    `).Scan(&userID)

	if err != nil {
		t.Fatal(err)
	}

	result, err := repo.GetByUserID(
		context.Background(), userID,
	)

	if result != nil ||
		!errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected subscription not found, got %v", err)
	}
}
