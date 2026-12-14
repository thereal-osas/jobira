package dealflow

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
	"github.com/rodrigueghenda/jobira/internal/domain/chat"
)

func TestDealFlowFinalAcceptance(t *testing.T) {
	dsn := os.Getenv("JOBIRA_DEALFLOW_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Acceptance database not configured")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx := context.Background()

	var database string
	var version int
	var dirty bool

	if err := db.QueryRowContext(ctx,
		"SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" && database != "jobira_talent_test_20261212182541" {
		t.Fatal("Incorrect acceptance database")
	}

	if err := db.QueryRowContext(ctx,
		"SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if (version != 67 && version != 77 && version != 78) || dirty {
		t.Fatal("Incorrect migration state")
	}

	var bookingID, conversationID uint

	err = db.QueryRowContext(ctx, `
        SELECT n.booking_id, c.id
        FROM dealflow_negotiations n
        JOIN conversations c ON c.application_id = n.application_id
        JOIN applications a ON a.id = n.application_id
        JOIN jobs j ON j.id = a.job_id
        JOIN users u ON u.id = j.client_id
        JOIN users p ON p.id = a.cleaner_id
        WHERE n.application_id = 166
          AND n.status = 'accepted'
          AND n.booking_id = c.booking_id
          AND u.id = 2753
          AND p.id = 2754
          AND u.email = 'dealflow.215e.client@example.invalid'
          AND p.email = 'dealflow.215e.cleaner@example.invalid'
    `).Scan(&bookingID, &conversationID)

	if err != nil {
		t.Fatal(err)
	}

	rates := bookings.NewSQLRateAgreementRepository(db)
	messages := chat.NewSQLRepository(db)

	t.Run("01_accepted_rate_immutable", func(t *testing.T) {
		_, err := rates.Upsert(
			ctx, bookingID, 2753, 1,
			bookings.UpsertRateAgreementRequest{
				AmountPence:   1250,
				Currency:      "GBP",
				RateType:      "hourly",
				PaymentMethod: "bank_transfer",
			},
		)

		if !errors.Is(err, bookings.ErrRateAgreementConflict) {
			t.Fatalf("expected agreement conflict, got %v", err)
		}
	})

	t.Run("02_cleaner_cannot_change_agreement", func(t *testing.T) {
		_, err := rates.Upsert(
			ctx, bookingID, 2754, 1,
			bookings.UpsertRateAgreementRequest{
				AmountPence:   2500,
				Currency:      "GBP",
				RateType:      "hourly",
				PaymentMethod: "cash",
			},
		)

		if !errors.Is(err, bookings.ErrRateAgreementConflict) {
			t.Fatalf("expected agreement conflict, got %v", err)
		}
	})

	t.Run("03_original_agreement_preserved", func(t *testing.T) {
		agreement, err := rates.GetByBookingID(ctx, bookingID)
		if err != nil {
			t.Fatal(err)
		}

		if agreement.AmountPence != 1550 ||
			agreement.Version != 1 ||
			agreement.ClientApprovedAt == nil ||
			agreement.CleanerApprovedAt == nil {
			t.Fatal("Original agreement changed")
		}
	})

	t.Run("04_ordinary_messages_still_available", func(t *testing.T) {
		for _, sender := range []uint{2753, 2754} {
			message := &chat.Message{
				ConversationID: conversationID,
				SenderID:       sender,
				MessageType:    "text",
				Content:        "DealFlow final acceptance ordinary message",
			}

			if err := messages.CreateMessage(ctx, message); err != nil {
				t.Fatal(err)
			}

			if message.ID == 0 {
				t.Fatal("Ordinary message not persisted")
			}
		}
	})

	t.Run("05_outsider_message_blocked", func(t *testing.T) {
		message := &chat.Message{
			ConversationID: conversationID,
			SenderID:       2755,
			MessageType:    "text",
			Content:        "Unauthorized acceptance message",
		}

		err := messages.CreateMessage(ctx, message)

		if !errors.Is(err, chat.ErrForbidden) {
			t.Fatalf("expected forbidden, got %v", err)
		}
	})

	t.Run("06_messages_do_not_consume_attempts", func(t *testing.T) {
		var attempts, offers int

		err := db.QueryRowContext(ctx, `
            SELECT n.attempt_count,
                (SELECT COUNT(*) FROM dealflow_offers o
                 WHERE o.negotiation_id = n.id)
            FROM dealflow_negotiations n
            WHERE n.application_id = 166
        `).Scan(&attempts, &offers)

		if err != nil {
			t.Fatal(err)
		}

		if attempts != 4 || offers != 4 {
			t.Fatal("Ordinary messaging changed negotiation attempts")
		}
	})
}
