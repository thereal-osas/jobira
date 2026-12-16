package reputation

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_CompanyLeaderboard(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer adminDB.Close()

	if err := adminDB.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var databaseName string
	if err := adminDB.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}
	if databaseName != "jobira_test" {
		t.Fatalf("refusing database %q", databaseName)
	}
	schema := fmt.Sprintf("reputation_test_%d", time.Now().UnixNano())

	_, err = adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	)
	if err != nil {
		t.Fatal(err)
	}

	defer func() {
		_, dropErr := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if dropErr != nil {
			t.Errorf("failed to remove test schema: %v", dropErr)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		testDSN = dsn
	}
	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
		CREATE TABLE users (
                id BIGINT PRIMARY KEY,
                account_status TEXT NOT NULL DEFAULT 'active'
            );

            INSERT INTO users(id)
            VALUES (101),(102),(103),(104);

            CREATE TABLE companies (
			id BIGINT PRIMARY KEY,
			owner_id BIGINT NOT NULL,
			name TEXT NOT NULL,
			account_type VARCHAR(30)
		);


-- Batch 19D: Persistent XP Ledger

CREATE TABLE xp_ledger (
    id BIGSERIAL PRIMARY KEY,

    actor_type VARCHAR(20) NOT NULL
        CHECK (actor_type IN ('cleaner', 'company')),

    actor_id BIGINT NOT NULL
        CHECK (actor_id > 0),

    event_code VARCHAR(100) NOT NULL,

    source_key VARCHAR(200) NOT NULL,

    points INTEGER NOT NULL
        CHECK (points > 0),

    awarded_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    CONSTRAINT xp_ledger_unique_reward
        UNIQUE (
            actor_type,
            actor_id,
            event_code,
            source_key
        )
);

CREATE TABLE xp_balances (
    actor_type VARCHAR(20) NOT NULL
        CHECK (actor_type IN ('cleaner', 'company')),

    actor_id BIGINT NOT NULL
        CHECK (actor_id > 0),

    total_xp BIGINT NOT NULL DEFAULT 0
        CHECK (total_xp >= 0),

    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),

    PRIMARY KEY (actor_type, actor_id)
);

CREATE INDEX idx_xp_ledger_actor
    ON xp_ledger (
        actor_type,
        actor_id,
        awarded_at DESC
    );

CREATE TABLE passport_historical_xp (
    user_id BIGINT PRIMARY KEY,
    experience_xp INTEGER NOT NULL DEFAULT 0
        CHECK (experience_xp BETWEEN 0 AND 5),
    references_xp INTEGER NOT NULL DEFAULT 0
        CHECK (references_xp BETWEEN 0 AND 5),
    portfolio_xp INTEGER NOT NULL DEFAULT 0
        CHECK (portfolio_xp BETWEEN 0 AND 5),
    total_xp INTEGER GENERATED ALWAYS AS (
        experience_xp + references_xp + portfolio_xp
    ) STORED CHECK (total_xp BETWEEN 0 AND 15),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

CREATE TABLE commercial_referral_qualifications (
            redemption_id BIGINT PRIMARY KEY,
            referrer_id BIGINT NOT NULL,
            points_awarded INTEGER NOT NULL CHECK (points_awarded = 2),
            revoked_at TIMESTAMPTZ
        );

        CREATE TABLE subscription_plans (
			id BIGINT PRIMARY KEY,
			is_active BOOLEAN NOT NULL,
			plan_type VARCHAR(30) NOT NULL
		);

		CREATE TABLE user_subscriptions (
			id BIGINT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			plan_id BIGINT,
			status TEXT NOT NULL,
			current_period_end TIMESTAMP,
			cancel_at TIMESTAMP
		);

		CREATE TABLE bookings (
			id BIGINT PRIMARY KEY,
			provider_company_id BIGINT,
			client_id BIGINT NOT NULL,
			cleaner_id BIGINT NOT NULL,
			status TEXT NOT NULL,
			cancelled_by BIGINT,
			client_rating INTEGER,
			client_would_hire_again BOOLEAN
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	// Active company, expired company, Duo and Small Team.
	_, err = db.ExecContext(ctx, `
		INSERT INTO companies (id, owner_id, name, account_type)
		VALUES
			(1, 101, 'Active Cleaning Company', 'company'),
			(2, 102, 'Expired Cleaning Company', 'company'),
			(3, 103, 'Duo Account', 'duo'),
			(4, 104, 'Small Team Account', 'small_team');

        INSERT INTO commercial_referral_qualifications
            (redemption_id, referrer_id, points_awarded, revoked_at)
        VALUES
            (1, 101, 2, NULL),
            (2, 101, 2, NULL),
            (3, 101, 2, NOW()),
            (4, 102, 2, NULL);

        INSERT INTO subscription_plans (id, is_active, plan_type)
		VALUES
			(1, TRUE, 'company'),
			(2, TRUE, 'duo'),
			(3, TRUE, 'small_team');

		INSERT INTO user_subscriptions
			(id, user_id, plan_id, status, current_period_end)
		VALUES
			(1, 101, 1, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(2, 102, 1, 'active', (NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day'),
			(3, 103, 2, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(4, 104, 3, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days');

		INSERT INTO bookings
			(id, provider_company_id, client_id, cleaner_id,
			 status, cancelled_by, client_rating,
			 client_would_hire_again)
		VALUES
			(1, 1, 201, 301, 'closed', NULL, 5, TRUE),
			(2, 1, 201, 301, 'closed', NULL, 4, TRUE),
			(3, 1, 202, 302, 'completed', NULL, NULL, NULL),
			(4, 1, 203, 303, 'cancelled', 303, NULL, NULL),
			(5, 2, 204, 304, 'closed', NULL, 5, TRUE),
			(6, 3, 205, 305, 'closed', NULL, 5, TRUE),
			(7, 4, 206, 306, 'closed', NULL, 5, TRUE);
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLCompanyLeaderboardRepository(db)

	entries, err := repo.ListCompanyLeaderboard(ctx)
	if err != nil {
		t.Fatalf("leaderboard SQL failed: %v", err)
	}

	if len(entries) != 1 {
		t.Fatalf(
			"expected only 1 eligible company, got %d: %+v",
			len(entries),
			entries,
		)
	}

	xpRepo := NewSQLRepository(db)

	for i := 0; i < 2; i++ {
		awarded, err := xpRepo.AwardXP(
			ctx, XPActorCompany, 1,
			XPCompletedBooking, "lifetime:completed_booking:1",
		)
		if err != nil {
			t.Fatal(err)
		}
		if awarded != (i == 0) {
			t.Fatal("incorrect duplicate reward handling")
		}
	}

	balance, err := xpRepo.GetXPBalance(ctx, XPActorCompany, 1)
	if err != nil {
		t.Fatal(err)
	}
	if balance.TotalXP != 5 {
		t.Fatalf("expected 5 persisted XP, got %d", balance.TotalXP)
	}

	entries, err = repo.ListCompanyLeaderboard(ctx)
	if err != nil || len(entries) != 1 {
		t.Fatalf("company XP query failed: %v", err)
	}
	if entries[0].LifetimeXP != 9 {
		t.Fatalf("expected 9 lifetime XP, got %d", entries[0].LifetimeXP)
	}

	_, err = db.ExecContext(ctx,
		"UPDATE commercial_referral_qualifications SET revoked_at=NOW() WHERE redemption_id=1")
	if err != nil {
		t.Fatal(err)
	}

	reversed, err := repo.ListCompanyLeaderboard(ctx)
	if err != nil || len(reversed) != 1 {
		t.Fatalf("referral reversal query failed: %v", err)
	}
	if reversed[0].LifetimeXP != 7 || reversed[0].ReferralPoints != 2 {
		t.Fatal("incorrect company referral reversal")
	}

	_, err = db.ExecContext(ctx,
		"UPDATE commercial_referral_qualifications SET revoked_at=NULL WHERE redemption_id=1")
	if err != nil {
		t.Fatal(err)
	}

	entry := entries[0]

	if entry.ReferralPoints != 4 {
		t.Fatalf("expected 4 active referral points, got %d",
			entry.ReferralPoints)
	}

	if entry.CompanyID != 1 {
		t.Fatalf(
			"expected company 1, got %d",
			entry.CompanyID,
		)
	}

	if entry.CompletedJobs != 3 {
		t.Errorf(
			"expected 3 completed jobs, got %d",
			entry.CompletedJobs,
		)
	}

	if entry.CleanerCancellations != 1 {
		t.Errorf(
			"expected 1 cleaner cancellation, got %d",
			entry.CleanerCancellations,
		)
	}

	if entry.TotalReviews != 2 {
		t.Errorf(
			"expected 2 reviews, got %d",
			entry.TotalReviews,
		)
	}

	if entry.AverageRating != 4.5 {
		t.Errorf(
			"expected average rating 4.5, got %.2f",
			entry.AverageRating,
		)
	}

	if entry.RepeatClients != 1 {
		t.Errorf(
			"expected 1 repeat client, got %d",
			entry.RepeatClients,
		)
	}

	if entry.RecommendationPercentage != 100 {
		t.Errorf(
			"expected recommendation percentage 100, got %d",
			entry.RecommendationPercentage,
		)
	}

	// Verify Duo accounts are isolated from Company and Small Team.
	duoEntries, err := repo.ListTeamLeaderboard(ctx, "duo")
	if err != nil {
		t.Fatalf("Duo leaderboard SQL failed: %v", err)
	}

	if len(duoEntries) != 1 {
		t.Fatalf(
			"expected 1 eligible Duo account, got %d: %+v",
			len(duoEntries),
			duoEntries,
		)
	}

	if duoEntries[0].LifetimeXP != 0 || duoEntries[0].ReferralPoints != 0 {
		t.Fatal("Duo inherited another account's referral points")
	}

	if duoEntries[0].CompanyID != 3 {
		t.Fatalf(
			"expected Duo account ID 3, got %d",
			duoEntries[0].CompanyID,
		)
	}

	// Verify Small Team accounts are isolated.
	smallTeamEntries, err := repo.ListTeamLeaderboard(ctx, "small_team")
	if err != nil {
		t.Fatalf("Small Team leaderboard SQL failed: %v", err)
	}

	if len(smallTeamEntries) != 1 {
		t.Fatalf(
			"expected 1 eligible Small Team account, got %d: %+v",
			len(smallTeamEntries),
			smallTeamEntries,
		)
	}

	if smallTeamEntries[0].LifetimeXP != 0 {
		t.Fatal("Small Team inherited another account XP")
	}
	if smallTeamEntries[0].CompanyID != 4 {
		t.Fatalf(
			"expected Small Team account ID 4, got %d",
			smallTeamEntries[0].CompanyID,
		)
	}

	for _, deadline := range []struct {
		name       string
		expression string
		allowed    bool
	}{
		{"future", "(NOW() AT TIME ZONE 'UTC') + INTERVAL '1 day'", true},
		{"reached", "(NOW() AT TIME ZONE 'UTC')", false},
		{"past", "(NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day'", false},
		{"resumed", "NULL", true},
	} {
		t.Run("scheduled_cancellation/"+deadline.name, func(t *testing.T) {
			_, err := db.ExecContext(ctx,
				"UPDATE user_subscriptions SET cancel_at = "+
					deadline.expression+" WHERE id IN (1, 3, 4)")
			if err != nil {
				t.Fatal(err)
			}

			companyEntries, err := repo.ListCompanyLeaderboard(ctx)
			if err != nil {
				t.Fatal(err)
			}

			duoEntries, err := repo.ListTeamLeaderboard(ctx, "duo")
			if err != nil {
				t.Fatal(err)
			}

			teamEntries, err := repo.ListTeamLeaderboard(ctx, "small_team")
			if err != nil {
				t.Fatal(err)
			}

			expected := 0
			if deadline.allowed {
				expected = 1
			}

			if len(companyEntries) != expected ||
				len(duoEntries) != expected ||
				len(teamEntries) != expected {
				t.Fatalf(
					"incorrect cancellation eligibility: company=%d duo=%d team=%d expected=%d",
					len(companyEntries), len(duoEntries),
					len(teamEntries), expected,
				)
			}

			if deadline.allowed {
				if companyEntries[0].CompanyID != 1 ||
					duoEntries[0].CompanyID != 3 ||
					teamEntries[0].CompanyID != 4 {
					t.Fatal("incorrect account family restored")
				}

				if companyEntries[0].CompletedJobs != 3 ||
					companyEntries[0].TotalReviews != 2 ||
					companyEntries[0].AverageRating != 4.5 ||
					companyEntries[0].RepeatClients != 1 {
					t.Fatal("company reputation history changed")
				}
			}

			var bookings int
			if err := db.QueryRowContext(ctx,
				"SELECT COUNT(*) FROM bookings",
			).Scan(&bookings); err != nil {
				t.Fatal(err)
			}

			if bookings != 7 {
				t.Fatalf("booking history changed: %d", bookings)
			}
		})
	}
}
