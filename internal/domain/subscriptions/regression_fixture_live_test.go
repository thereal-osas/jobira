package subscriptions

import (
	"context"
	"fmt"
	"testing"
	"time"
)

func TestLiveSubscriptionRegressionFixtures(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	ctx := context.Background()

	var database string
	var version int
	var dirty bool

	err := db.QueryRowContext(ctx, `
        SELECT current_database(), version, dirty
        FROM schema_migrations
    `).Scan(&database, &version, &dirty)

	if err != nil ||
		database != "jobira_talent_test_20261212182541" ||
		version != 78 || dirty {
		t.Fatalf("unsafe fixture database: %v", err)
	}

	var existing int

	if err := db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM user_subscriptions",
	).Scan(&existing); err != nil || existing != 0 {
		t.Fatalf("expected empty subscription fixtures: %d %v", existing, err)
	}

	var users []uint

	t.Cleanup(func() {
		for _, id := range users {
			if _, err := db.ExecContext(ctx,
				"DELETE FROM user_subscriptions WHERE user_id=$1",
				id,
			); err != nil {
				t.Errorf("subscription cleanup: %v", err)
			}

			if _, err := db.ExecContext(ctx,
				"DELETE FROM users WHERE id=$1",
				id,
			); err != nil {
				t.Errorf("user cleanup: %v", err)
			}
		}

		var remaining int
		if err := db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM user_subscriptions",
		).Scan(&remaining); err != nil || remaining != 0 {
			t.Errorf("fixture cleanup incomplete: %d %v", remaining, err)
		}
	})

	var planID uint

	if err := db.QueryRowContext(ctx, `
        SELECT id FROM subscription_plans
        WHERE role_type='client'
          AND plan_type='household'
          AND subscription_tier='legacy'
          AND billing_interval='annual'
          AND is_active=TRUE
        LIMIT 1
    `).Scan(&planID); err != nil {
		t.Fatal(err)
	}

	now := time.Now().UTC().Truncate(time.Second)

	for i := 0; i < 3; i++ {
		var userID uint

		email := fmt.Sprintf(
			"subscription-regression-%d-%d@example.invalid",
			now.UnixNano(), i,
		)

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name,email,password_hash,
                role,account_family,account_status
            )
            VALUES ($1,$2,$3,'client','household','active')
            RETURNING id
        `, "Subscription Regression", email,
			"test-fixture-not-a-real-password",
		).Scan(&userID)

		if err != nil {
			t.Fatal(err)
		}

		users = append(users, userID)

		var cancelAt interface{}
		end := now.Add(48 * time.Hour)

		if i == 1 {
			cancelAt = now.Add(24 * time.Hour)
		}

		if i == 2 {
			end = now.Add(-time.Hour)
		}

		_, err = db.ExecContext(ctx, `
            INSERT INTO user_subscriptions (
                user_id,plan_id,status,
                current_period_start,current_period_end,
                cancel_at,updated_at
            )
            VALUES ($1,$2,'active',$3,$4,$5,NOW())
        `, userID, planID,
			now.Add(-72*time.Hour), end, cancelAt)

		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("cancellation_retrieval",
		TestLiveCancellationSecurityRetrieval)

	t.Run("cancellation_entitlements",
		TestLiveCancellationSecurityEntitlements)

	t.Run("existing_subscription",
		TestLiveSubscriptionRetrievalExisting)

	t.Run("all_subscription_records",
		TestLiveSubscriptionRetrievalAllRecords)
}
