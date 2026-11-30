package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestWebhookRecoveryInterruptedEvents(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	cutoff := time.Now().UTC().Add(-15 * time.Minute)

	mock.ExpectExec(
		`(?s)UPDATE stripe_webhook_events.*status = 'failed'.*processing_token = NULL.*processed_at = NULL.*WHERE status = 'processing'.*processing_started_at < \$1`,
	).
		WithArgs(cutoff).
		WillReturnResult(sqlmock.NewResult(0, 3))

	recovered, err := repo.RecoverInterruptedWebhookEvents(
		context.Background(),
		cutoff,
	)

	if err != nil {
		t.Fatal(err)
	}

	if recovered != 3 {
		t.Fatalf("expected 3 recovered events, got %d", recovered)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookRecoveryRejectsInvalidCutoff(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	cutoffs := []time.Time{
		{},
		time.Now().UTC().Add(time.Hour),
	}

	for _, cutoff := range cutoffs {
		recovered, err := repo.RecoverInterruptedWebhookEvents(
			context.Background(),
			cutoff,
		)

		if !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v", err)
		}

		if recovered != 0 {
			t.Fatal("invalid cutoff recovered events")
		}
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}

func TestWebhookRecoveryDatabaseFailure(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	cutoff := time.Now().UTC().Add(-15 * time.Minute)

	databaseErr := errors.New("database unavailable")

	mock.ExpectExec("UPDATE stripe_webhook_events").
		WithArgs(cutoff).
		WillReturnError(databaseErr)

	recovered, err := repo.RecoverInterruptedWebhookEvents(
		context.Background(),
		cutoff,
	)

	if !errors.Is(err, databaseErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if recovered != 0 {
		t.Fatal("database failure must not report recovered events")
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
