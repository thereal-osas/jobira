package subscriptionaccess

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func newExpirySecurityDB(t *testing.T) *sql.DB {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_EXPIRY_TEST") != "1" {
		t.Skip("live expiry tests not enabled")
	}

	databaseURL := os.Getenv("DATABASE_URL")

	if databaseURL == "" {
		t.Fatal("DATABASE_URL is required")
	}

	db, err := sql.Open("postgres", databaseURL)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	return db
}

func assertEffectiveExpiryStatus(
	t *testing.T,
	db *sql.DB,
	status interface{},
	periodEndOffset interface{},
	cancelAtOffset interface{},
	expected string,
) {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	query := `
        SELECT ` + effectiveSubscriptionStatusSQL + `
        FROM (
            SELECT
                $1::text AS status,
                (NOW() AT TIME ZONE 'UTC')
                    + $2::interval AS current_period_end,
                (NOW() AT TIME ZONE 'UTC')
                    + $3::interval AS cancel_at
        ) us
    `

	var actual string

	err := db.QueryRowContext(
		ctx,
		query,
		status,
		periodEndOffset,
		cancelAtOffset,
	).Scan(&actual)

	if err != nil {
		t.Fatal(err)
	}

	if actual != expected {
		t.Fatalf(
			"expected status %q, got %q",
			expected,
			actual,
		)
	}

	t.Logf("Effective subscription status: %s", actual)
}

func TestLiveExpiryPreservesPaidAccess(t *testing.T) {
	db := newExpirySecurityDB(t)

	t.Run("active monthly subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "30 days", nil, "active",
		)
	})

	t.Run("active annual subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "365 days", nil, "active",
		)
	})

	t.Run("scheduled cancellation in future", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "30 days", "10 days", "active",
		)
	})

	t.Run("one second of paid access remaining", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "1 second", nil, "active",
		)
	})
}

func TestLiveExpiryRejectsExpiredBillingPeriods(t *testing.T) {
	db := newExpirySecurityDB(t)

	t.Run("expired billing period", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "-1 day", nil, "expired",
		)
	})

	t.Run("exact billing expiry boundary", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "0 seconds", nil, "expired",
		)
	})

	t.Run("missing billing expiry", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", nil, nil, "expired",
		)
	})

	t.Run("future cancellation cannot extend billing", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "-1 day", "30 days", "expired",
		)
	})
}

func TestLiveExpiryEnforcesCancellationDeadline(t *testing.T) {
	db := newExpirySecurityDB(t)

	t.Run("scheduled cancellation reached", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "30 days", "0 seconds", "expired",
		)
	})

	t.Run("scheduled cancellation passed", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "30 days", "-1 day", "expired",
		)
	})

	t.Run("immediate cancellation", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "cancelled", "30 days", nil, "cancelled",
		)
	})

	t.Run("Stripe cancellation spelling", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "canceled", "30 days", nil, "canceled",
		)
	})
}

func TestLiveExpiryPreservesNonPaidStates(t *testing.T) {
	db := newExpirySecurityDB(t)

	t.Run("resumed subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "active", "30 days", nil, "active",
		)
	})

	t.Run("past due subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "past_due", "30 days", nil, "past_due",
		)
	})

	t.Run("existing expired subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "expired", "30 days", nil, "expired",
		)
	})

	t.Run("free trial state", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "trial", nil, nil, "trial",
		)
	})

	t.Run("no subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, nil, nil, nil, "none",
		)
	})

	t.Run("unpaid subscription", func(t *testing.T) {
		assertEffectiveExpiryStatus(
			t, db, "unpaid", "30 days", nil, "unpaid",
		)
	})
}
