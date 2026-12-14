package reputation

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_SoloLeaderboard(t *testing.T) {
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
		t.Fatalf(
			"refusing to run integration test against %q",
			databaseName,
		)
	}

	schema := fmt.Sprintf(
		"reputation_solo_test_%d",
		time.Now().UnixNano(),
	)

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
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if dropErr != nil {
			t.Errorf("schema cleanup failed: %v", dropErr)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		t.Fatal(err)
	}
	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
		CREATE TABLE users (
 account_status TEXT NOT NULL DEFAULT 'active',
			id BIGINT PRIMARY KEY,
			full_name TEXT NOT NULL
		);

		CREATE TABLE cleaner_reputation (
			cleaner_id BIGINT PRIMARY KEY,
			average_rating DOUBLE PRECISION NOT NULL DEFAULT 0,
			total_reviews INTEGER NOT NULL DEFAULT 0,
			completed_jobs INTEGER NOT NULL DEFAULT 0,
			repeat_clients INTEGER NOT NULL DEFAULT 0,
			would_hire_again_count INTEGER NOT NULL DEFAULT 0,
			recommendation_percentage INTEGER NOT NULL DEFAULT 0,
			total_bookings INTEGER NOT NULL DEFAULT 0,
			cleaner_cancellations INTEGER NOT NULL DEFAULT 0,
			confirmed_no_shows INTEGER NOT NULL DEFAULT 0,
			eligible_response_messages INTEGER NOT NULL DEFAULT 0,
			responded_messages INTEGER NOT NULL DEFAULT 0,
			average_response_minutes DOUBLE PRECISION NOT NULL DEFAULT 0,
			badge TEXT NOT NULL DEFAULT '',
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW()
		);

		CREATE TABLE cleaner_profiles (
			user_id BIGINT PRIMARY KEY,
			location TEXT,
			country TEXT,
			city TEXT,
			region TEXT,
			postcode_area TEXT,
			is_verified BOOLEAN,
			verification_status TEXT
		);

		CREATE TABLE companies (
                id BIGINT PRIMARY KEY,
                name TEXT NOT NULL,
                owner_id BIGINT NOT NULL DEFAULT 1
		);

		CREATE TABLE company_members (
			user_id BIGINT NOT NULL,
			company_id BIGINT NOT NULL,
			role TEXT,
			status TEXT,
			created_at TIMESTAMP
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
			plan_type TEXT NOT NULL
		);

		CREATE TABLE user_subscriptions (
			id BIGINT PRIMARY KEY,
			user_id BIGINT NOT NULL,
			plan_id BIGINT NOT NULL,
			status TEXT NOT NULL,
			current_period_end TIMESTAMP,
			cancel_at TIMESTAMP
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO users (id, full_name)
		VALUES
			(101, 'Active Solo'),
			(102, 'Expired Solo'),
			(103, 'Duo Cleaner'),
			(104, 'Small Team Cleaner'),
			(105, 'Company Cleaner'),
			(106, 'Cancelled Solo'),
			(107, 'Inactive Plan Solo'),
			(108, 'Solo Without Subscription');

		INSERT INTO cleaner_reputation (cleaner_id)
		VALUES
			(101), (102), (103), (104),
			(105), (106), (107), (108);

        INSERT INTO commercial_referral_qualifications
            (redemption_id, referrer_id, points_awarded, revoked_at)
        VALUES
            (1, 101, 2, NULL),
            (2, 101, 2, NULL),
            (3, 101, 2, NOW()),
            (4, 102, 2, NULL);

        INSERT INTO subscription_plans
			(id, is_active, plan_type)
		VALUES
			(1, TRUE, 'solo'),
			(2, TRUE, 'duo'),
			(3, TRUE, 'small_team'),
			(4, TRUE, 'company'),
			(5, FALSE, 'solo');

		INSERT INTO user_subscriptions
			(id, user_id, plan_id, status, current_period_end)
		VALUES
			(1, 101, 1, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(2, 102, 1, 'active', (NOW() AT TIME ZONE 'UTC') - INTERVAL '1 day'),
			(3, 103, 2, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(4, 104, 3, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(5, 105, 4, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(6, 106, 1, 'cancelled', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days'),
			(7, 107, 5, 'active', (NOW() AT TIME ZONE 'UTC') + INTERVAL '30 days');
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	t.Run("disabled_plan_paid_entitlement", func(t *testing.T) {
		var status string
		var periodEnd time.Time
		var planActive bool

		err := db.QueryRowContext(ctx, `
            SELECT us.status, us.current_period_end, sp.is_active
            FROM user_subscriptions us
            JOIN subscription_plans sp ON sp.id = us.plan_id
            WHERE us.user_id = 107
        `).Scan(&status, &periodEnd, &planActive)

		if err != nil {
			t.Fatal(err)
		}

		if status != "active" ||
			!periodEnd.After(time.Now().UTC()) ||
			planActive {
			t.Fatalf(
				"invalid disabled-plan fixture: status=%s periodEnd=%v planActive=%v",
				status, periodEnd, planActive,
			)
		}

		scenarios := []struct {
			name      string
			status    string
			periodEnd time.Time
			cancelAt  *time.Time
			eligible  bool
		}{
			{
				"valid_paid_period",
				"active",
				periodEnd,
				nil,
				true,
			},
			{
				"expired_paid_period",
				"active",
				time.Now().UTC().Add(-time.Hour),
				nil,
				false,
			},
			{
				"elapsed_cancellation",
				"active",
				periodEnd,
				func() *time.Time {
					value := time.Now().UTC().Add(-time.Hour)
					return &value
				}(),
				false,
			},
			{
				"failed_payment",
				"past_due",
				periodEnd,
				nil,
				false,
			},
		}

		for _, scenario := range scenarios {
			t.Run(scenario.name, func(t *testing.T) {
				_, err := db.ExecContext(ctx, `
                    UPDATE user_subscriptions
                    SET status = $1,
                        current_period_end = $2,
                        cancel_at = $3
                    WHERE user_id = 107
                `,
					scenario.status,
					scenario.periodEnd,
					scenario.cancelAt,
				)

				if err != nil {
					t.Fatal(err)
				}

				entries, err := repo.ListLeaderboard(
					ctx,
					LeaderboardFilters{AccountType: "solo"},
				)

				if err != nil {
					t.Fatal(err)
				}

				expected := 1
				if scenario.eligible {
					expected = 2
				}

				if len(entries) != expected {
					t.Fatalf(
						"eligible cleaners=%d expected=%d",
						len(entries), expected,
					)
				}

				found101 := false
				found107 := false

				for _, entry := range entries {
					switch entry.CleanerID {
					case 101:
						found101 = true
					case 107:
						found107 = true
					default:
						t.Fatalf(
							"unexpected eligible cleaner: %d",
							entry.CleanerID,
						)
					}
				}

				if !found101 || found107 != scenario.eligible {
					t.Fatalf(
						"incorrect eligibility: cleaner101=%v cleaner107=%v expected107=%v",
						found101,
						found107,
						scenario.eligible,
					)
				}
			})
		}

		// Preserve the original single-eligible-cleaner
		// fixture for the remaining lifecycle assertions.
		_, err = db.ExecContext(ctx, `
            UPDATE user_subscriptions
            SET status = 'active',
                current_period_end = $1,
                cancel_at = NULL
            WHERE user_id = 107
        `, time.Now().UTC().Add(-time.Hour))

		if err != nil {
			t.Fatal(err)
		}
	})

	soloEntries, err := repo.ListLeaderboard(
		ctx,
		LeaderboardFilters{AccountType: "solo"},
	)
	if err != nil {
		t.Fatalf("Solo leaderboard query failed: %v", err)
	}

	if len(soloEntries) != 1 {
		t.Fatalf(
			"expected exactly 1 eligible Solo cleaner, got %d: %+v",
			len(soloEntries),
			soloEntries,
		)
	}

	for i := 0; i < 2; i++ {
		awarded, err := repo.AwardXP(
			ctx, XPActorCleaner, 101,
			XPCompletedBooking, "lifetime:completed_booking:1",
		)
		if err != nil {
			t.Fatal(err)
		}
		if awarded != (i == 0) {
			t.Fatal("incorrect duplicate cleaner reward handling")
		}
	}

	awarded, err := repo.AwardXP(
		ctx, XPActorCleaner, 101,
		XPPositiveVerifiedReview, "lifetime:positive_verified_review:1",
	)
	if err != nil || !awarded {
		t.Fatalf("positive review reward failed: %v", err)
	}

	balance, err := repo.GetXPBalance(ctx, XPActorCleaner, 101)
	if err != nil {
		t.Fatal(err)
	}
	if balance.TotalXP != 8 {
		t.Fatalf("expected 8 persisted XP, got %d", balance.TotalXP)
	}

	soloEntries, err = repo.ListLeaderboard(
		ctx, LeaderboardFilters{AccountType: "solo"},
	)
	if err != nil || len(soloEntries) != 1 {
		t.Fatalf("Solo XP query failed: %v", err)
	}
	if soloEntries[0].LifetimeXP != 12 {
		t.Fatalf("expected 12 lifetime XP, got %d", soloEntries[0].LifetimeXP)
	}

	_, err = db.ExecContext(ctx,
		"UPDATE commercial_referral_qualifications SET revoked_at=NOW() WHERE redemption_id=1")
	if err != nil {
		t.Fatal(err)
	}

	reversed, err := repo.ListLeaderboard(
		ctx, LeaderboardFilters{AccountType: "solo"},
	)
	if err != nil || len(reversed) != 1 {
		t.Fatalf("Solo reversal query failed: %v", err)
	}
	if reversed[0].LifetimeXP != 10 || reversed[0].ReferralPoints != 2 {
		t.Fatal("incorrect Solo referral reversal")
	}

	_, err = db.ExecContext(ctx,
		"UPDATE commercial_referral_qualifications SET revoked_at=NULL WHERE redemption_id=1")
	if err != nil {
		t.Fatal(err)
	}

	if soloEntries[0].ReferralPoints != 4 {
		t.Fatalf("expected 4 active referral points, got %d",
			soloEntries[0].ReferralPoints)
	}

	if soloEntries[0].CleanerID != 101 {
		t.Fatalf(
			"expected cleaner 101, got %d",
			soloEntries[0].CleanerID,
		)
	}

	generalEntries, err := repo.ListLeaderboard(
		ctx,
		LeaderboardFilters{},
	)
	if err != nil {
		t.Fatalf("general leaderboard query failed: %v", err)
	}

	if len(generalEntries) != 8 {
		t.Fatalf(
			"expected 8 general leaderboard entries, got %d",
			len(generalEntries),
		)
	}

	ids := make([]int, 0, len(generalEntries))
	for _, entry := range generalEntries {
		ids = append(ids, int(entry.CleanerID))
	}
	sort.Ints(ids)

	for i, id := range ids {
		expected := 101 + i
		if id != expected {
			t.Fatalf(
				"expected general leaderboard cleaner %d, got %d",
				expected,
				id,
			)
		}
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
					deadline.expression+" WHERE id = 1")
			if err != nil {
				t.Fatal(err)
			}

			entries, err := repo.ListLeaderboard(
				ctx, LeaderboardFilters{AccountType: "solo"},
			)
			if err != nil {
				t.Fatal(err)
			}

			expected := 0
			if deadline.allowed {
				expected = 1
			}

			if len(entries) != expected {
				t.Fatalf("expected %d Solo entries, got %d",
					expected, len(entries))
			}

			if deadline.allowed && entries[0].CleanerID != 101 {
				t.Fatal("incorrect Solo cleaner restored")
			}

			general, err := repo.ListLeaderboard(
				ctx, LeaderboardFilters{},
			)
			if err != nil {
				t.Fatal(err)
			}

			if len(general) != 8 {
				t.Fatal("general reputation history changed")
			}

			var records int
			if err := db.QueryRowContext(ctx,
				"SELECT COUNT(*) FROM cleaner_reputation",
			).Scan(&records); err != nil {
				t.Fatal(err)
			}

			if records != 8 {
				t.Fatal("reputation records were removed")
			}
		})
	}
}
