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

	_ "github.com/lib/pq"
)

func newLiveWebhookRepository(t *testing.T) *SQLRepository {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_WEBHOOK_TEST") != "1" {
		t.Skip("live webhook tests not enabled")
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
		15*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	schema := fmt.Sprintf(
		"webhook_test_%d",
		time.Now().UnixNano(),
	)

	if _, err := db.ExecContext(
		ctx,
		"CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := db.Exec(
			"DROP SCHEMA " + schema + " CASCADE",
		); err != nil {
			t.Errorf("schema cleanup failed: %v", err)
		}
	})

	connectorURL := databaseURL
	separator := "?"

	for _, character := range databaseURL {
		if character == '?' {
			separator = "&"
			break
		}
	}

	connectorURL += separator + "search_path=" + schema

	isolatedDB, err := sql.Open(
		"postgres",
		connectorURL,
	)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		isolatedDB.Close()
	})

	isolatedDB.SetMaxOpenConns(8)
	isolatedDB.SetMaxIdleConns(4)

	var activeSchema string

	if err := isolatedDB.QueryRowContext(
		ctx,
		"SELECT current_schema()",
	).Scan(&activeSchema); err != nil {
		t.Fatal(err)
	}

	if activeSchema != schema {
		t.Fatalf(
			"schema isolation failed: %s",
			activeSchema,
		)
	}

	_, err = isolatedDB.ExecContext(
		ctx,
		`
        CREATE TABLE stripe_webhook_events
        (
            LIKE public.stripe_webhook_events
            INCLUDING ALL
        )
        `,
	)

	if err != nil {
		t.Fatal(err)
	}

	return NewSQLRepository(isolatedDB)
}

func TestLiveWebhookConcurrentClaims(t *testing.T) {
	repo := newLiveWebhookRepository(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	const workers = 12

	type result struct {
		claimed bool
		err     error
	}

	results := make(chan result, workers)
	start := make(chan struct{})

	var wg sync.WaitGroup

	for i := 0; i < workers; i++ {
		wg.Add(1)

		go func(worker int) {
			defer wg.Done()

			<-start

			claimed, err := repo.ClaimWebhookEvent(
				ctx,
				"evt_concurrent",
				"invoice.paid",
				fmt.Sprintf("token_%d", worker),
			)

			results <- result{
				claimed: claimed,
				err:     err,
			}
		}(i)
	}

	close(start)
	wg.Wait()
	close(results)

	winners := 0

	for result := range results {
		if result.err != nil {
			t.Fatal(result.err)
		}

		if result.claimed {
			winners++
		}
	}

	if winners != 1 {
		t.Fatalf(
			"expected exactly one successful claim, got %d",
			winners,
		)
	}

	var count int
	var attempts int

	err := repo.db.QueryRowContext(
		ctx,
		`
        SELECT COUNT(*), COALESCE(MAX(attempt_count), 0)
        FROM stripe_webhook_events
        WHERE stripe_event_id = $1
        `,
		"evt_concurrent",
	).Scan(&count, &attempts)

	if err != nil {
		t.Fatal(err)
	}

	if count != 1 || attempts != 1 {
		t.Fatalf(
			"expected one event and one attempt, got %d/%d",
			count,
			attempts,
		)
	}

	t.Log("12 concurrent workers: exactly one claim")
}

func TestLiveWebhookFailedEventRetry(t *testing.T) {
	repo := newLiveWebhookRepository(t)
	ctx := context.Background()

	claimed, err := repo.ClaimWebhookEvent(
		ctx,
		"evt_retry",
		"invoice.paid",
		"original_token",
	)

	if err != nil || !claimed {
		t.Fatalf("initial claim failed: %v", err)
	}

	if err := repo.MarkWebhookEventFailed(
		ctx,
		"evt_retry",
		"original_token",
	); err != nil {
		t.Fatal(err)
	}

	claimed, err = repo.ClaimWebhookEvent(
		ctx,
		"evt_retry",
		"invoice.paid",
		"retry_token",
	)

	if err != nil || !claimed {
		t.Fatalf("retry claim failed: %v", err)
	}

	err = repo.MarkWebhookEventProcessed(
		ctx,
		"evt_retry",
		"original_token",
	)

	if !errors.Is(err, ErrWebhookEventClaimLost) {
		t.Fatalf("outdated token accepted: %v", err)
	}

	if err := repo.MarkWebhookEventProcessed(
		ctx,
		"evt_retry",
		"retry_token",
	); err != nil {
		t.Fatal(err)
	}

	claimed, err = repo.ClaimWebhookEvent(
		ctx,
		"evt_retry",
		"invoice.paid",
		"third_token",
	)

	if err != nil || claimed {
		t.Fatalf(
			"completed event was reclaimed: %v",
			err,
		)
	}

	var status string
	var attempts int

	err = repo.db.QueryRowContext(
		ctx,
		`
        SELECT status, attempt_count
        FROM stripe_webhook_events
        WHERE stripe_event_id = $1
        `,
		"evt_retry",
	).Scan(&status, &attempts)

	if err != nil {
		t.Fatal(err)
	}

	if status != "processed" || attempts != 2 {
		t.Fatalf(
			"unexpected final state: %s/%d",
			status,
			attempts,
		)
	}

	t.Log("Failed event retried; outdated token rejected")
}

func TestLiveWebhookInterruptedRecovery(t *testing.T) {
	repo := newLiveWebhookRepository(t)
	ctx := context.Background()

	events := []string{
		"evt_interrupted",
		"evt_completed",
		"evt_recent",
	}

	for _, eventID := range events {
		claimed, err := repo.ClaimWebhookEvent(
			ctx,
			eventID,
			"invoice.paid",
			eventID+"_token",
		)

		if err != nil || !claimed {
			t.Fatalf("claim failed: %s: %v", eventID, err)
		}
	}

	if err := repo.MarkWebhookEventProcessed(
		ctx,
		"evt_completed",
		"evt_completed_token",
	); err != nil {
		t.Fatal(err)
	}

	_, err := repo.db.ExecContext(
		ctx,
		`
        UPDATE stripe_webhook_events
        SET processing_started_at =
            NOW() - INTERVAL '1 hour'
        WHERE stripe_event_id IN (
            'evt_interrupted',
            'evt_completed'
        )
        `,
	)

	if err != nil {
		t.Fatal(err)
	}

	recovered, err := repo.RecoverInterruptedWebhookEvents(
		ctx,
		time.Now().UTC().Add(-15*time.Minute),
	)

	if err != nil {
		t.Fatal(err)
	}

	if recovered != 1 {
		t.Fatalf(
			"expected one recovered event, got %d",
			recovered,
		)
	}

	expected := map[string]string{
		"evt_interrupted": "failed",
		"evt_completed":   "processed",
		"evt_recent":      "processing",
	}

	for eventID, expectedStatus := range expected {
		status, err := repo.GetWebhookEventStatus(
			ctx,
			eventID,
		)

		if err != nil {
			t.Fatal(err)
		}

		if status != expectedStatus {
			t.Fatalf(
				"%s: expected %s, got %s",
				eventID,
				expectedStatus,
				status,
			)
		}
	}

	claimed, err := repo.ClaimWebhookEvent(
		ctx,
		"evt_interrupted",
		"invoice.paid",
		"recovered_token",
	)

	if err != nil || !claimed {
		t.Fatalf("recovered event claim failed: %v", err)
	}

	if err := repo.MarkWebhookEventProcessed(
		ctx,
		"evt_interrupted",
		"recovered_token",
	); err != nil {
		t.Fatal(err)
	}

	t.Log("Interrupted event recovered and completed")
	t.Log("Completed and recent events preserved")
}
