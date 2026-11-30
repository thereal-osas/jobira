package billing

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestWebhookEventRepositoryClaim(t *testing.T) {
	ctx := context.Background()

	t.Run("new event", func(t *testing.T) {
		repo, mock := newBillingRepositoryTest(t)

		mock.ExpectQuery("INSERT INTO stripe_webhook_events").
			WithArgs("evt_test", "invoice.paid", "token_1").
			WillReturnRows(
				sqlmock.NewRows(
					[]string{"stripe_event_id"},
				).AddRow("evt_test"),
			)

		claimed, err := repo.ClaimWebhookEvent(
			ctx,
			"evt_test",
			"invoice.paid",
			"token_1",
		)

		if err != nil || !claimed {
			t.Fatalf("expected claim, got %v, %v", claimed, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("duplicate or processing event", func(t *testing.T) {
		repo, mock := newBillingRepositoryTest(t)

		mock.ExpectQuery("INSERT INTO stripe_webhook_events").
			WithArgs("evt_test", "invoice.paid", "token_2").
			WillReturnError(sql.ErrNoRows)

		claimed, err := repo.ClaimWebhookEvent(
			ctx,
			"evt_test",
			"invoice.paid",
			"token_2",
		)

		if err != nil || claimed {
			t.Fatalf("expected rejected claim, got %v, %v", claimed, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("database failure", func(t *testing.T) {
		repo, mock := newBillingRepositoryTest(t)

		dbErr := errors.New("database unavailable")

		mock.ExpectQuery("INSERT INTO stripe_webhook_events").
			WithArgs("evt_test", "invoice.paid", "token_1").
			WillReturnError(dbErr)

		claimed, err := repo.ClaimWebhookEvent(
			ctx,
			"evt_test",
			"invoice.paid",
			"token_1",
		)

		if claimed || !errors.Is(err, dbErr) {
			t.Fatalf("expected database error, got %v, %v", claimed, err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestWebhookEventRepositoryCompletion(t *testing.T) {
	ctx := context.Background()

	t.Run("successful processing", func(t *testing.T) {
		repo, mock := newBillingRepositoryTest(t)

		mock.ExpectExec("UPDATE stripe_webhook_events").
			WithArgs("evt_test", "token_1", "processed").
			WillReturnResult(sqlmock.NewResult(0, 1))

		err := repo.MarkWebhookEventProcessed(
			ctx,
			"evt_test",
			"token_1",
		)

		if err != nil {
			t.Fatal(err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("incorrect processing token", func(t *testing.T) {
		repo, mock := newBillingRepositoryTest(t)

		mock.ExpectExec("UPDATE stripe_webhook_events").
			WithArgs("evt_test", "wrong_token", "processed").
			WillReturnResult(sqlmock.NewResult(0, 0))

		err := repo.MarkWebhookEventProcessed(
			ctx,
			"evt_test",
			"wrong_token",
		)

		if !errors.Is(err, ErrWebhookEventClaimLost) {
			t.Fatalf("expected claim lost, got %v", err)
		}

		if err := mock.ExpectationsWereMet(); err != nil {
			t.Fatal(err)
		}
	})
}

func TestWebhookEventRepositoryFailureAndRetry(t *testing.T) {
	repo, mock := newBillingRepositoryTest(t)

	ctx := context.Background()

	mock.ExpectExec("UPDATE stripe_webhook_events").
		WithArgs("evt_test", "token_1", "failed").
		WillReturnResult(sqlmock.NewResult(0, 1))

	if err := repo.MarkWebhookEventFailed(
		ctx,
		"evt_test",
		"token_1",
	); err != nil {
		t.Fatal(err)
	}

	mock.ExpectQuery("SELECT status").
		WithArgs("evt_test").
		WillReturnRows(
			sqlmock.NewRows([]string{"status"}).
				AddRow("failed"),
		)

	status, err := repo.GetWebhookEventStatus(
		ctx,
		"evt_test",
	)

	if err != nil || status != "failed" {
		t.Fatalf("expected failed status, got %q, %v", status, err)
	}

	mock.ExpectQuery("INSERT INTO stripe_webhook_events").
		WithArgs("evt_test", "invoice.paid", "token_2").
		WillReturnRows(
			sqlmock.NewRows(
				[]string{"stripe_event_id"},
			).AddRow("evt_test"),
		)

	claimed, err := repo.ClaimWebhookEvent(
		ctx,
		"evt_test",
		"invoice.paid",
		"token_2",
	)

	if err != nil || !claimed {
		t.Fatalf("expected retry claim, got %v, %v", claimed, err)
	}

	if err := mock.ExpectationsWereMet(); err != nil {
		t.Fatal(err)
	}
}
