package billing

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_SubscriptionResubscription(t *testing.T) {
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

	schema := fmt.Sprintf("billing_test_%d", time.Now().UnixNano())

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
			t.Errorf("failed to remove test schema: %v", dropErr)
		}
	}()

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		// Support PostgreSQL keyword-style connection strings.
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
        id BIGINT PRIMARY KEY
    );

        CREATE TABLE billing_checkout_sessions (
            id BIGSERIAL PRIMARY KEY,
            user_id BIGINT NOT NULL,
            plan_id BIGINT NOT NULL,
            stripe_session_id TEXT NOT NULL UNIQUE,
            stripe_customer_id TEXT,
            stripe_subscription_id TEXT UNIQUE,
            status TEXT NOT NULL DEFAULT 'created',
            created_at TIMESTAMP NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMP NOT NULL DEFAULT NOW()
        );

    CREATE TABLE user_subscriptions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE,
			plan_id BIGINT,
			status TEXT NOT NULL DEFAULT 'trial',
			stripe_subscription_id TEXT,
			current_period_start TIMESTAMP,
			current_period_end TIMESTAMP,
			cancel_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW()
		)
	`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(
		ctx,
		`INSERT INTO users (id) VALUES ($1)`,
		uint(999001),
	)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	userID := uint(999001)
	planID := uint(13)

	startA := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	endA := startA.AddDate(0, 1, 0)

	startB := time.Date(2026, 11, 15, 12, 0, 0, 0, time.UTC)
	endB := startB.AddDate(0, 1, 0)

	_, err = db.ExecContext(ctx, `
            INSERT INTO billing_checkout_sessions (
                id,
                user_id,
                plan_id,
                stripe_session_id,
                stripe_customer_id,
                stripe_subscription_id,
                status
            )
            VALUES (
                1, $1, $2, 'cs_test_A',
                'cus_resubscription_test',
                'sub_test_A', 'completed'
            )
        `, userID, planID)

	if err != nil {
		t.Fatalf("seed checkout A: %v", err)
	}

	// 1. Activate subscription A.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_A", startA, endA,
	)
	if err != nil {
		t.Fatalf("activate A: %v", err)
	}

	// 2. Cancel subscription A.
	_, err = db.ExecContext(ctx, `
		UPDATE user_subscriptions
		SET status = 'cancelled'
		WHERE user_id = $1
	`, userID)
	if err != nil {
		t.Fatal(err)
	}

	// 3. Old checkout must not reactivate cancelled A.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_A", startA, endA,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected cancelled replay rejection, got %v", err)
	}

	_, err = db.ExecContext(ctx, `
            INSERT INTO billing_checkout_sessions (
                id,
                user_id,
                plan_id,
                stripe_session_id,
                stripe_customer_id,
                stripe_subscription_id,
                status
            )
            VALUES (
                2, $1, $2, 'cs_test_B',
                'cus_resubscription_test',
                'sub_test_B', 'completed'
            )
        `, userID, planID)

	if err != nil {
		t.Fatalf("seed checkout B: %v", err)
	}

	// 4. New subscription B must activate.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_B", startB, endB,
	)
	if err != nil {
		t.Fatalf("activate B: %v", err)
	}

	// 5. Old subscription A must not replace B.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, "sub_test_A", startA, endA,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf("expected stale A rejection, got %v", err)
	}

	var subscriptionID, status string

	err = db.QueryRowContext(ctx, `
		SELECT stripe_subscription_id, status
		FROM user_subscriptions
		WHERE user_id = $1
	`, userID).Scan(&subscriptionID, &status)
	if err != nil {
		t.Fatal(err)
	}

	if subscriptionID != "sub_test_B" || status != "active" {
		t.Fatalf(
			"unexpected final subscription: %s (%s)",
			subscriptionID, status,
		)
	}

	t.Log("PASS: A activated, cancelled, replay rejected, B activated, old A rejected")
}

func TestIntegration_SubscriptionPaymentRecovery(t *testing.T) {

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
		t.Fatal("history fixture requires jobira_test")
	}

	var migrationVersion int
	var migrationDirty bool

	if err := adminDB.QueryRowContext(
		ctx,
		"SELECT version, dirty FROM public.schema_migrations",
	).Scan(&migrationVersion, &migrationDirty); err != nil {
		t.Fatal(err)
	}

	if (migrationVersion != 65 && migrationVersion != 74 && migrationVersion != 78) || migrationDirty {
		t.Fatal("expected clean migration 65, 74 or 78")
	}

	schema := fmt.Sprintf(
		"billing_recovery_test_%d",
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
        id BIGINT PRIMARY KEY
    );
		CREATE TABLE billing_customers (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE,
			stripe_customer_id TEXT NOT NULL UNIQUE
		);

        CREATE TABLE billing_checkout_sessions (
            id BIGSERIAL PRIMARY KEY,
            user_id BIGINT NOT NULL,
            plan_id BIGINT NOT NULL,
            stripe_session_id TEXT NOT NULL UNIQUE,
            stripe_customer_id TEXT,
            stripe_subscription_id TEXT UNIQUE,
            status TEXT NOT NULL DEFAULT 'created',
            created_at TIMESTAMP NOT NULL DEFAULT NOW(),
            updated_at TIMESTAMP NOT NULL DEFAULT NOW()
        );

		CREATE TABLE user_subscriptions (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE,
			plan_id BIGINT,
			status TEXT NOT NULL DEFAULT 'trial',
			stripe_subscription_id TEXT,
			current_period_start TIMESTAMP,
			current_period_end TIMESTAMP,
			cancel_at TIMESTAMP,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW()
		);
	`)
	if err != nil {
		t.Fatal(err)
	}

	const (
		userID     = uint(999002)
		planID     = uint(13)
		customerID = "cus_recovery_test"
		subA       = "sub_recovery_A"
		subB       = "sub_recovery_B"
	)

	_, err = db.ExecContext(
		ctx,
		`INSERT INTO users (id) VALUES ($1)`,
		userID,
	)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
		INSERT INTO billing_customers (
			user_id,
			stripe_customer_id
		)
		VALUES ($1, $2)
	`, userID, customerID)
	if err != nil {
		t.Fatal(err)
	}

	// History fixtures are deliberately isolated from public data.
	historyStatements := []string{
		`CREATE TABLE cleaner_profiles (
            user_id BIGINT PRIMARY KEY REFERENCES users(id),
            bio TEXT NOT NULL,
            hourly_rate INTEGER NOT NULL,
            is_verified BOOLEAN NOT NULL
        )`,
		`CREATE TABLE reviews (
            id BIGINT PRIMARY KEY,
            cleaner_id BIGINT NOT NULL REFERENCES users(id),
            rating INTEGER NOT NULL,
            comment TEXT NOT NULL
        )`,
		`CREATE TABLE cleaner_reputation (
            cleaner_id BIGINT PRIMARY KEY REFERENCES users(id),
            average_rating NUMERIC NOT NULL,
            total_reviews INTEGER NOT NULL,
            completed_jobs INTEGER NOT NULL
        )`,
		`CREATE TABLE xp_balances (
            actor_type TEXT NOT NULL,
            actor_id BIGINT NOT NULL,
            total_xp BIGINT NOT NULL,
            PRIMARY KEY (actor_type, actor_id)
        )`,
		`CREATE TABLE xp_ledger (
            id BIGINT PRIMARY KEY,
            actor_type TEXT NOT NULL,
            actor_id BIGINT NOT NULL,
            event_code TEXT NOT NULL,
            source_key TEXT NOT NULL,
            points INTEGER NOT NULL
        )`,
		`CREATE TABLE favorite_cleaners (
            client_id BIGINT NOT NULL REFERENCES users(id),
            cleaner_id BIGINT NOT NULL REFERENCES users(id),
            PRIMARY KEY (client_id, cleaner_id)
        )`,
		`CREATE TABLE bookings (
            id BIGINT PRIMARY KEY,
            cleaner_id BIGINT NOT NULL REFERENCES users(id),
            client_id BIGINT NOT NULL REFERENCES users(id),
            status TEXT NOT NULL
        )`,
		`CREATE TABLE booking_rate_agreements (
            id BIGINT PRIMARY KEY,
            booking_id BIGINT NOT NULL REFERENCES bookings(id),
            amount_pence BIGINT NOT NULL,
            currency TEXT NOT NULL
        )`,
		`CREATE TABLE conversations (
            id BIGINT PRIMARY KEY,
            booking_id BIGINT NOT NULL REFERENCES bookings(id),
            cleaner_id BIGINT NOT NULL REFERENCES users(id),
            client_id BIGINT NOT NULL REFERENCES users(id)
        )`,
		`CREATE TABLE messages (
            id BIGINT PRIMARY KEY,
            conversation_id BIGINT NOT NULL REFERENCES conversations(id),
            sender_id BIGINT NOT NULL REFERENCES users(id),
            content TEXT NOT NULL,
            is_read BOOLEAN NOT NULL
        )`,
		`CREATE TABLE verification_requests (
            id BIGINT PRIMARY KEY,
            user_id BIGINT NOT NULL REFERENCES users(id),
            verification_type TEXT NOT NULL,
            document_url TEXT NOT NULL,
            status TEXT NOT NULL
        )`,
		`INSERT INTO users (id) VALUES (999003)`,
		`INSERT INTO cleaner_profiles VALUES
            (999002, 'History fixture cleaner', 1500, true)`,
		`INSERT INTO reviews VALUES
            (1, 999002, 5, 'Excellent cleaning service')`,
		`INSERT INTO cleaner_reputation VALUES
            (999002, 4.9, 25, 30)`,
		`INSERT INTO xp_balances VALUES
            ('cleaner', 999002, 450)`,
		`INSERT INTO xp_ledger VALUES
            (1, 'cleaner', 999002, 'fixture_event', 'fixture_source', 450)`,
		`INSERT INTO favorite_cleaners VALUES
            (999003, 999002)`,
		`INSERT INTO bookings VALUES
            (1, 999002, 999003, 'completed')`,
		`INSERT INTO booking_rate_agreements VALUES
            (1, 1, 6000, 'GBP')`,
		`INSERT INTO conversations VALUES
            (1, 1, 999002, 999003)`,
		`INSERT INTO messages VALUES
            (1, 1, 999003, 'Thank you for the clean', true)`,
		`INSERT INTO verification_requests VALUES
            (1, 999002, 'insurance', 'fixture://insurance', 'approved')`,
	}

	for _, statement := range historyStatements {
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatalf("seed history fixture: %v", err)
		}
	}

	historyGroups := []struct {
		name   string
		tables []string
	}{
		{"profiles_and_verification", []string{
			"cleaner_profiles",
			"verification_requests",
		}},
		{"reviews_and_ratings", []string{
			"reviews",
		}},
		{"reputation_and_xp", []string{
			"cleaner_reputation",
			"xp_balances",
			"xp_ledger",
		}},
		{"favourites_and_bookings", []string{
			"favorite_cleaners",
			"bookings",
			"booking_rate_agreements",
		}},
		{"messages_and_conversations", []string{
			"conversations",
			"messages",
		}},
	}

	historySnapshot := func(table string) string {
		t.Helper()

		var snapshot string

		query := fmt.Sprintf(
			"SELECT COALESCE(jsonb_agg(to_jsonb(h) ORDER BY to_jsonb(h)), '[]'::jsonb)::text FROM %s h",
			pq.QuoteIdentifier(table),
		)

		if err := db.QueryRowContext(ctx, query).Scan(&snapshot); err != nil {
			t.Fatalf("snapshot %s: %v", table, err)
		}

		return snapshot
	}

	historyBefore := make(map[string]string)

	for _, group := range historyGroups {
		for _, table := range group.tables {
			snapshot := historySnapshot(table)

			if snapshot == "[]" {
				t.Fatalf("empty history fixture: %s", table)
			}

			historyBefore[table] = snapshot
		}
	}

	assertPreservedHistory := func(stage string) {
		t.Helper()

		for _, group := range historyGroups {
			passed := t.Run(stage+"/"+group.name, func(t *testing.T) {
				for _, table := range group.tables {
					actual := historySnapshot(table)

					if actual != historyBefore[table] {
						t.Errorf(
							"history changed in %s: expected %s, got %s",
							table,
							historyBefore[table],
							actual,
						)
					}
				}
			})

			if !passed {
				t.FailNow()
			}
		}
	}

	assertPreservedHistory("baseline")

	repo := NewSQLRepository(db)

	startA := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	endA := startA.AddDate(0, 1, 0)

	startRenewed := endA
	endRenewed := startRenewed.AddDate(0, 1, 0)

	startB := endRenewed.AddDate(0, 0, 1)
	endB := startB.AddDate(0, 1, 0)

	assertSubscription := func(
		wantID string,
		wantStatus string,
		wantEnd time.Time,
	) {
		t.Helper()

		var gotID, gotStatus string
		var gotEnd time.Time

		err := db.QueryRowContext(ctx, `
			SELECT
				stripe_subscription_id,
				status,
				current_period_end
			FROM user_subscriptions
			WHERE user_id = $1
		`, userID).Scan(&gotID, &gotStatus, &gotEnd)
		if err != nil {
			t.Fatal(err)
		}

		if gotID != wantID {
			t.Fatalf(
				"subscription ID: expected %q, got %q",
				wantID, gotID,
			)
		}

		if gotStatus != wantStatus {
			t.Fatalf(
				"status: expected %q, got %q",
				wantStatus, gotStatus,
			)
		}

		if !gotEnd.Equal(wantEnd) {
			t.Fatalf(
				"period end: expected %v, got %v",
				wantEnd, gotEnd,
			)
		}
	}

	_, err = db.ExecContext(ctx, `
            INSERT INTO billing_checkout_sessions (
                id,
                user_id,
                plan_id,
                stripe_session_id,
                stripe_customer_id,
                stripe_subscription_id,
                status
            )
            VALUES (
                1, $1, $2, 'cs_recovery_A',
                $3, $4, 'completed'
            )
        `, userID, planID, customerID, subA)

	if err != nil {
		t.Fatalf("seed recovery checkout A: %v", err)
	}

	// 1. Create an active subscription.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, subA, startA, endA,
	)
	if err != nil {
		t.Fatalf("activate subscription A: %v", err)
	}

	assertSubscription(subA, "active", endA)
	assertPreservedHistory("initial_activation")

	// 2. Simulate a failed payment.
	err = repo.UpdateUserSubscriptionStatusByStripeIDs(
		ctx,
		customerID,
		subA,
		"past_due",
	)
	if err != nil {
		t.Fatalf("mark subscription past_due: %v", err)
	}

	assertSubscription(subA, "past_due", endA)
	assertPreservedHistory("failed_payment")

	// 3. Successful payment restores active status.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startRenewed,
		endRenewed,
	)
	if err != nil {
		t.Fatalf("recover payment: %v", err)
	}

	assertSubscription(subA, "active", endRenewed)
	t.Log("PASS: past_due -> active payment recovery")
	assertPreservedHistory("payment_recovery")

	// 4. An older invoice cannot shorten the billing period.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startA,
		endA,
	)
	if !errors.Is(err, ErrStaleSubscriptionPeriod) {
		t.Fatalf(
			"expected stale period rejection, got %v",
			err,
		)
	}

	assertSubscription(subA, "active", endRenewed)
	t.Log("PASS: stale invoice rejected")
	assertPreservedHistory("stale_invoice_rejected")

	// 5. Cancel subscription A.
	err = repo.UpdateUserSubscriptionStatusByStripeIDs(
		ctx,
		customerID,
		subA,
		"cancelled",
	)
	if err != nil {
		t.Fatalf("cancel subscription A: %v", err)
	}

	assertSubscription(subA, "cancelled", endRenewed)

	assertPreservedHistory("terminal_cancellation")
	// 6. A cancelled subscription cannot renew.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startRenewed,
		endRenewed,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected cancelled renewal rejection, got %v",
			err,
		)
	}

	assertSubscription(subA, "cancelled", endRenewed)
	t.Log("PASS: cancelled subscription renewal rejected")
	assertPreservedHistory("cancelled_renewal_rejected")

	_, err = db.ExecContext(ctx, `
            INSERT INTO billing_checkout_sessions (
                id,
                user_id,
                plan_id,
                stripe_session_id,
                stripe_customer_id,
                stripe_subscription_id,
                status
            )
            VALUES (
                2, $1, $2, 'cs_recovery_B',
                $3, $4, 'completed'
            )
        `, userID, planID, customerID, subB)

	if err != nil {
		t.Fatalf("seed recovery checkout B: %v", err)
	}

	// 7. A replacement subscription may activate.
	err = repo.ActivateUserSubscription(
		ctx, userID, planID, subB, startB, endB,
	)
	if err != nil {
		t.Fatalf("activate replacement subscription: %v", err)
	}

	assertSubscription(subB, "active", endB)

	assertPreservedHistory("replacement_subscription")
	// 8. An invoice for the old subscription cannot affect B.
	err = repo.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		customerID,
		subA,
		startRenewed,
		endRenewed,
	)
	if !errors.Is(err, ErrSubscriptionNotFound) {
		t.Fatalf(
			"expected old subscription rejection, got %v",
			err,
		)
	}

	assertSubscription(subB, "active", endB)
	t.Log("PASS: old subscription invoice cannot modify replacement")
	assertPreservedHistory("old_subscription_replay_rejected")
}

func TestIntegration_BillingCustomerConcurrentUpsert(t *testing.T) {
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

	schema := fmt.Sprintf(
		"billing_customer_concurrency_%d",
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
			t.Errorf("drop test schema: %v", dropErr)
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

	db.SetMaxOpenConns(5)

	_, err = db.ExecContext(ctx, `
		CREATE TABLE users (
			id BIGINT PRIMARY KEY
		);

		CREATE TABLE billing_customers (
			id BIGSERIAL PRIMARY KEY,
			user_id BIGINT NOT NULL UNIQUE REFERENCES users(id),
			email TEXT NOT NULL,
			stripe_customer_id TEXT NOT NULL UNIQUE,
			created_at TIMESTAMP NOT NULL,
			updated_at TIMESTAMP NOT NULL
		);

		INSERT INTO users (id) VALUES (5);
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	var wg sync.WaitGroup
	start := make(chan struct{})

	results := make([]error, 2)
	customerIDs := []string{
		"cus_concurrent_A",
		"cus_concurrent_B",
	}

	for i := 0; i < 2; i++ {
		wg.Add(1)

		go func(index int) {
			defer wg.Done()

			<-start

			results[index] = repo.UpsertBillingCustomer(
				ctx,
				5,
				"test@example.com",
				customerIDs[index],
			)
		}(i)
	}

	close(start)
	wg.Wait()

	successCount := 0
	conflictCount := 0

	for _, result := range results {
		switch {
		case result == nil:
			successCount++

		case errors.Is(result, ErrCustomerConflict):
			conflictCount++

		default:
			t.Fatalf("unexpected upsert error: %v", result)
		}
	}

	if successCount != 1 {
		t.Fatalf(
			"expected 1 successful upsert, got %d",
			successCount,
		)
	}

	if conflictCount != 1 {
		t.Fatalf(
			"expected 1 customer conflict, got %d",
			conflictCount,
		)
	}

	var savedCustomerID string
	var rowCount int

	err = db.QueryRowContext(ctx, `
		SELECT stripe_customer_id
		FROM billing_customers
		WHERE user_id = $1
	`, 5).Scan(&savedCustomerID)
	if err != nil {
		t.Fatal(err)
	}

	err = db.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM billing_customers
		WHERE user_id = $1
	`, 5).Scan(&rowCount)
	if err != nil {
		t.Fatal(err)
	}

	if rowCount != 1 {
		t.Fatalf(
			"expected exactly 1 customer mapping, got %d",
			rowCount,
		)
	}

	if savedCustomerID != customerIDs[0] &&
		savedCustomerID != customerIDs[1] {
		t.Fatalf(
			"unexpected saved customer ID: %s",
			savedCustomerID,
		)
	}
}

func TestIntegration_BillingCustomerCreationRecovery(t *testing.T) {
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

	schema := fmt.Sprintf(
		"billing_recovery_test_%d",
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
		_, err := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if err != nil {
			t.Errorf("cleanup schema: %v", err)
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

	db.SetMaxOpenConns(5)

	_, err = db.ExecContext(ctx, `
		CREATE TABLE users (
			id BIGINT PRIMARY KEY
		);

		CREATE TABLE billing_customer_creation_attempts (
			id BIGINT GENERATED BY DEFAULT AS IDENTITY PRIMARY KEY,
			user_id BIGINT NOT NULL
				REFERENCES users(id) ON DELETE CASCADE,
			idempotency_key TEXT NOT NULL UNIQUE,
			status TEXT NOT NULL DEFAULT 'pending'
				CHECK (status IN (
					'pending',
					'creating',
					'created',
					'reconciliation_required'
				)),
			stripe_customer_id TEXT UNIQUE,
			created_at TIMESTAMP NOT NULL DEFAULT NOW(),
			updated_at TIMESTAMP NOT NULL DEFAULT NOW(),
			UNIQUE (user_id),
			CHECK (
				status <> 'created'
				OR stripe_customer_id IS NOT NULL
			)
		);

		INSERT INTO users (id) VALUES (5), (6), (7);
	`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	t.Run("CreateAndReuseAttempt", func(t *testing.T) {
		first, err := repo.GetOrCreateCustomerCreationAttempt(
			ctx, 5, "jobira-user-5-v1",
		)
		if err != nil {
			t.Fatal(err)
		}
		if first.Status != "pending" {
			t.Fatalf("expected pending, got %s", first.Status)
		}

		second, err := repo.GetOrCreateCustomerCreationAttempt(
			ctx, 5, "different-key",
		)
		if err != nil {
			t.Fatal(err)
		}
		if second.ID != first.ID ||
			second.IdempotencyKey != "jobira-user-5-v1" {
			t.Fatal("existing attempt was not preserved")
		}
	})

	t.Run("ConcurrentClaim", func(t *testing.T) {
		var wg sync.WaitGroup
		start := make(chan struct{})
		results := make(chan bool, 2)
		errs := make(chan error, 2)

		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start

				claimed, err := repo.ClaimCustomerCreationAttempt(
					ctx, 5,
				)
				results <- claimed
				errs <- err
			}()
		}

		close(start)
		wg.Wait()
		close(results)
		close(errs)

		for err := range errs {
			if err != nil {
				t.Fatal(err)
			}
		}

		successes := 0
		for claimed := range results {
			if claimed {
				successes++
			}
		}

		if successes != 1 {
			t.Fatalf(
				"expected exactly one successful claim, got %d",
				successes,
			)
		}
	})

	t.Run("RepeatedClaimRejected", func(t *testing.T) {
		claimed, err := repo.ClaimCustomerCreationAttempt(ctx, 5)
		if err != nil {
			t.Fatal(err)
		}
		if claimed {
			t.Fatal("creating attempt must not be claimed again")
		}
	})

	t.Run("MarkCreatedAndReuse", func(t *testing.T) {
		for i := 0; i < 2; i++ {
			err := repo.MarkCustomerCreationAttemptCreated(
				ctx, 5, "cus_jobira_5",
			)
			if err != nil {
				t.Fatal(err)
			}
		}

		attempt, err := repo.GetOrCreateCustomerCreationAttempt(
			ctx, 5, "jobira-user-5-v1",
		)
		if err != nil {
			t.Fatal(err)
		}
		if attempt.Status != "created" ||
			attempt.StripeCustomerID == nil ||
			*attempt.StripeCustomerID != "cus_jobira_5" {
			t.Fatal("customer creation was not persisted")
		}
	})

	t.Run("ConflictingCustomerRejected", func(t *testing.T) {
		err := repo.MarkCustomerCreationAttemptCreated(
			ctx, 5, "cus_different",
		)
		if !errors.Is(err, ErrCustomerConflict) {
			t.Fatalf(
				"expected ErrCustomerConflict, got %v",
				err,
			)
		}
	})

	t.Run("ReconciliationBlocksClaims", func(t *testing.T) {
		_, err := repo.GetOrCreateCustomerCreationAttempt(
			ctx, 6, "jobira-user-6-v1",
		)
		if err != nil {
			t.Fatal(err)
		}

		claimed, err := repo.ClaimCustomerCreationAttempt(ctx, 6)
		if err != nil || !claimed {
			t.Fatalf("claim failed: %v", err)
		}

		err = repo.MarkCustomerCreationAttemptForReconciliation(
			ctx, 6,
		)
		if err != nil {
			t.Fatal(err)
		}

		claimed, err = repo.ClaimCustomerCreationAttempt(ctx, 6)
		if err != nil {
			t.Fatal(err)
		}
		if claimed {
			t.Fatal("unresolved attempt was claimed again")
		}
	})

	t.Run("PendingCannotBeMarkedCreated", func(t *testing.T) {
		_, err := repo.GetOrCreateCustomerCreationAttempt(
			ctx, 7, "jobira-user-7-v1",
		)
		if err != nil {
			t.Fatal(err)
		}

		err = repo.MarkCustomerCreationAttemptCreated(
			ctx, 7, "cus_unclaimed",
		)
		if !errors.Is(err, ErrCustomerConflict) {
			t.Fatalf(
				"expected ErrCustomerConflict, got %v",
				err,
			)
		}
	})
}
