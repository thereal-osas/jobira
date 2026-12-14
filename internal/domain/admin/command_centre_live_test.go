package admin

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestCommandCentreLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_COMMAND_CENTRE_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Command Centre acceptance database not configured")
	}

	parsed, err := url.Parse(dsn)
	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_test" {
		t.Fatal("Unsafe acceptance database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal("Database connection initialization failed")
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 30*time.Second,
	)
	defer cancel()

	var database string
	var version int
	var dirty bool

	if err := db.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" || (version != 71 && version != 74) || dirty {
		t.Fatal("Unexpected acceptance database state")
	}

	repo := NewCommandCentreRepository(db)

	result, err := repo.Overview(ctx)
	if err != nil {
		t.Fatal(err)
	}

	sum := func(values map[string]int64) int64 {
		var total int64
		for _, count := range values {
			total += count
		}
		return total
	}

	t.Run("01_platform_overview", func(t *testing.T) {
		if result.GeneratedAt.IsZero() ||
			result.GeneratedAt.Location() != time.UTC {
			t.Fatal("Invalid overview timestamp")
		}

		var expected int64

		if err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM users WHERE role <> 'admin'`,
		).Scan(&expected); err != nil {
			t.Fatal(err)
		}

		if result.Accounts.Total != expected {
			t.Fatal("Incorrect account total")
		}
	})

	t.Run("02_account_status", func(t *testing.T) {
		if result.Accounts.Enabled+
			result.Accounts.Suspended != result.Accounts.Total {
			t.Fatal("Account status totals do not reconcile")
		}
	})

	t.Run("03_account_family", func(t *testing.T) {
		if sum(result.Accounts.ByFamily) != result.Accounts.Total {
			t.Fatal("Account family totals do not reconcile")
		}
	})

	t.Run("04_registration_growth", func(t *testing.T) {
		a := result.Accounts

		if a.NewLast7Days < 0 ||
			a.NewLast7Days > a.NewLast30Days ||
			a.NewLast30Days > a.Total {
			t.Fatal("Invalid registration growth")
		}
	})

	t.Run("05_subscription_payment_ledger", func(t *testing.T) {
		var gross int64

		if err := db.QueryRowContext(ctx, `
            SELECT COALESCE(SUM(amount_paid_pence), 0)::bigint
            FROM commercial_subscription_payments
            WHERE currency = 'gbp'
        `).Scan(&gross); err != nil {
			t.Fatal(err)
		}

		r := result.Revenue

		if r.RecordedSubscriptionPaymentsPence+
			r.ReversedSubscriptionPaymentsPence != gross {
			t.Fatal("Subscription payment totals do not reconcile")
		}

		if r.RecordedSubscriptionPayments30DaysPence >
			r.RecordedSubscriptionPaymentsPence {
			t.Fatal("Invalid recent payment total")
		}
	})

	t.Run("06_paid_posting_ledger", func(t *testing.T) {
		var expected int64

		if err := db.QueryRowContext(ctx, `
            SELECT COALESCE(SUM(amount_pence), 0)::bigint
            FROM job_posting_payments
            WHERE status = 'paid'
            AND LOWER(currency) = 'gbp'
        `).Scan(&expected); err != nil {
			t.Fatal(err)
		}

		if result.Revenue.RecordedPaidPostingPence != expected {
			t.Fatal("Paid posting totals do not reconcile")
		}
	})

	t.Run("07_subscription_and_conversion", func(t *testing.T) {
		r := result.Revenue

		if r.StandardSubscriptions+
			r.PremiumSubscriptions != r.ActivePaidSubscriptions {
			t.Fatal("Subscription tiers do not reconcile")
		}

		if r.AccountsWithRecordedPayment > r.EligibleAccounts ||
			r.RecordedPaymentConversionPercent < 0 ||
			r.RecordedPaymentConversionPercent > 100 {
			t.Fatal("Invalid payment conversion")
		}
	})

	t.Run("08_marketplace_activity", func(t *testing.T) {
		a := result.Activity
		m := result.Marketplace

		if sum(a.JobsByStatus) != m.Jobs ||
			sum(a.ApplicationsByStatus) != m.Applications ||
			sum(a.BookingsByStatus) != m.Bookings {
			t.Fatal("Marketplace totals do not reconcile")
		}

		if a.JobsLast30Days > m.Jobs ||
			a.ApplicationsLast30Days > m.Applications ||
			a.BookingsLast30Days > m.Bookings ||
			a.ClientConfirmedCompletions > m.Bookings {
			t.Fatal("Invalid marketplace activity")
		}
	})

	t.Run("09_verification_and_media", func(t *testing.T) {
		var verifications, media int64

		if err := db.QueryRowContext(ctx, `
            SELECT
                (SELECT COUNT(*) FROM verification_requests),
                (SELECT COUNT(*) FROM profile_media)
        `).Scan(&verifications, &media); err != nil {
			t.Fatal(err)
		}

		if sum(result.Moderation.VerificationsByStatus) != verifications ||
			sum(result.Moderation.MediaByStatus) != media {
			t.Fatal("Verification or media totals do not reconcile")
		}
	})

	t.Run("10_reports_and_moderation", func(t *testing.T) {
		var reports, cleanerReports int64

		if err := db.QueryRowContext(ctx, `
            SELECT
                (SELECT COUNT(*) FROM reports),
                (SELECT COUNT(*) FROM cleaner_reports)
        `).Scan(&reports, &cleanerReports); err != nil {
			t.Fatal(err)
		}

		if sum(result.Moderation.ReportsByStatus) != reports ||
			sum(result.Moderation.CleanerReportsByStatus) != cleanerReports {
			t.Fatal("Moderation totals do not reconcile")
		}
	})
}
