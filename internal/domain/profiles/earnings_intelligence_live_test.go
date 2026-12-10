package profiles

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

func TestSoloEarningsIntelligenceLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_EARNINGS_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("Earnings test database not configured")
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

	var database string
	var version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		database != "jobira_test" ||
		version != 74 ||
		dirty {
		t.Fatal("Unexpected database state", err)
	}

	repo := NewPassportRepository(db)

	var soloID uint

	err = db.QueryRowContext(ctx, `
        SELECT id
        FROM users
        WHERE role = 'cleaner'
          AND account_family = 'solo'
          AND account_status = 'active'
        ORDER BY id
        LIMIT 1
    `).Scan(&soloID)

	if err != nil {
		t.Fatal("Active Solo fixture required", err)
	}

	var result EarningsIntelligence

	if !t.Run("01_authorized_solo_repository", func(t *testing.T) {
		var err error

		result, err = repo.GetSoloEarningsIntelligence(
			ctx, soloID,
		)

		if err != nil {
			t.Fatal(err)
		}
	}) {
		t.Fatal("Earnings repository execution failed")
	}

	t.Run("02_currency_and_payment_disclosure", func(t *testing.T) {
		if result.Currency != "GBP" ||
			result.PaymentReceiptVerified {
			t.Fatal("Incorrect financial disclosure")
		}
	})

	t.Run("03_aggregate_consistency", func(t *testing.T) {
		if result.EstimatedTotalValuePence !=
			result.AgreedFixedValuePence+
				result.EstimatedHourlyValuePence {
			t.Fatal("Earnings aggregate mismatch")
		}

		if result.ConfirmedBookings >
			result.CompletedBookings {
			t.Fatal("Invalid booking totals")
		}

		if result.BookingsWithoutApprovedRate >
			result.ConfirmedBookings {
			t.Fatal("Invalid missing-rate count")
		}
	})

	t.Run("04_zero_identity_denied", func(t *testing.T) {
		_, err := repo.GetSoloEarningsIntelligence(ctx, 0)

		if !errors.Is(err, ErrPassportForbidden) {
			t.Fatal("Invalid identity was not denied", err)
		}
	})

	t.Run("05_non_solo_account_denied", func(t *testing.T) {
		var outsider uint

		email := "earnings226-" +
			time.Now().UTC().Format("20060102150405.000000000") +
			"@example.invalid"

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name,
                email,
                password_hash,
                role,
                account_family,
                account_status
            )
            VALUES (
                'Earnings Acceptance Household',
                $1,
                'test-only-not-a-password',
                'client',
                'household',
                'active'
            )
            RETURNING id
        `, email).Scan(&outsider)

		if err != nil {
			t.Fatal("Create non-Solo fixture", err)
		}

		t.Cleanup(func() {
			cleanupCtx, cancel := context.WithTimeout(
				context.Background(), 10*time.Second,
			)
			defer cancel()

			_, cleanupErr := db.ExecContext(cleanupCtx, `
                DELETE FROM users
                WHERE id = $1 AND email = $2
            `, outsider, email)

			if cleanupErr != nil {
				t.Errorf("Fixture cleanup failed: %v", cleanupErr)
			}
		})

		_, err = repo.GetSoloEarningsIntelligence(
			ctx, outsider,
		)

		if !errors.Is(err, ErrPassportForbidden) {
			t.Fatal("Non-Solo access was not denied", err)
		}
	})
}
