package reputation

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestLifetimeTransactionLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("Test database URL required")
	}

	parsed, err := url.Parse(dsn)
	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Unsafe test database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	var database string
	if err := tx.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&database); err != nil ||
		database != "jobira_test" {
		t.Fatal("Incorrect database")
	}

	const actorID uint = 900000001

	var existing bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1 FROM xp_ledger WHERE actor_id=$1
            UNION ALL
            SELECT 1 FROM xp_balances WHERE actor_id=$1
        )
    `, actorID).Scan(&existing)

	if err != nil || existing {
		t.Fatal("Test actor unavailable")
	}

	balance := func(kind XPActorType) int64 {
		t.Helper()

		var total int64

		err := tx.QueryRowContext(ctx, `
            SELECT COALESCE((
                SELECT total_xp FROM xp_balances
                WHERE actor_type=$1 AND actor_id=$2
            ),0)
        `, kind, actorID).Scan(&total)

		if err != nil {
			t.Fatal(err)
		}

		return total
	}

	award := func(
		kind XPActorType,
		event XPEvent,
		source uint,
		expected bool,
	) {
		t.Helper()

		awarded, err := AwardLifetimeEventTx(
			ctx, tx, kind, actorID, event, source,
		)

		if err != nil || awarded != expected {
			t.Fatalf(
				"event=%s awarded=%v expected=%v err=%v",
				event, awarded, expected, err,
			)
		}
	}

	t.Run("completed_booking", func(t *testing.T) {
		award(XPActorCleaner, XPCompletedBooking, 1, true)

		if balance(XPActorCleaner) != 5 {
			t.Fatal("Incorrect booking reward")
		}
	})

	t.Run("duplicate_prevention", func(t *testing.T) {
		award(XPActorCleaner, XPCompletedBooking, 1, false)

		if balance(XPActorCleaner) != 5 {
			t.Fatal("Duplicate booking reward")
		}
	})

	t.Run("positive_review_and_repeat", func(t *testing.T) {
		award(XPActorCleaner, XPPositiveVerifiedReview, 1, true)
		award(XPActorCleaner, XPRepeatBooking, 1, true)

		if balance(XPActorCleaner) != 11 {
			t.Fatal("Incorrect review or repeat reward")
		}
	})

	t.Run("credential_rewards", func(t *testing.T) {
		award(XPActorCleaner, XPVerifiedCredential, 1, true)
		award(XPActorCleaner, XPVerifiedCredential, 1, false)
		award(XPActorCleaner, XPVerifiedCredential, 2, true)

		if balance(XPActorCleaner) != 21 {
			t.Fatal("Incorrect credential rewards")
		}
	})

	t.Run("reliability_once", func(t *testing.T) {
		award(XPActorCleaner, XPReliabilityMilestone, 1, true)
		award(XPActorCleaner, XPReliabilityMilestone, 1, false)

		if balance(XPActorCleaner) != 31 {
			t.Fatal("Incorrect reliability reward")
		}
	})

	t.Run("booking_milestones", func(t *testing.T) {
		for _, event := range CompletedBookingMilestones(1000) {
			award(XPActorCleaner, event, 1000, true)
			award(XPActorCleaner, event, 1001, false)
		}

		if balance(XPActorCleaner) != 456 {
			t.Fatal("Incorrect milestone total")
		}
	})

	t.Run("company_actor_isolation", func(t *testing.T) {
		award(XPActorCompany, XPCompletedBooking, 1, true)

		if balance(XPActorCompany) != 5 ||
			balance(XPActorCleaner) != 456 {
			t.Fatal("XP actor isolation failed")
		}
	})

	t.Run("paid_referral_rejected", func(t *testing.T) {
		awarded, err := AwardLifetimeEventTx(
			ctx, tx, XPActorCleaner, actorID,
			XPPaidReferral, 1,
		)

		if err == nil || awarded ||
			balance(XPActorCleaner) != 456 {
			t.Fatal("Referral ledger isolation failed")
		}
	})

	t.Run("transaction_rollback", func(t *testing.T) {
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}

		var count int

		err := db.QueryRowContext(ctx, `
            SELECT
                (SELECT COUNT(*) FROM xp_ledger
                 WHERE actor_id=$1)
                +
                (SELECT COUNT(*) FROM xp_balances
                 WHERE actor_id=$1)
        `, actorID).Scan(&count)

		if err != nil || count != 0 {
			t.Fatal("XP transaction rollback failed")
		}
	})
}
