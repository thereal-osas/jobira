package dealflow

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
)

func TestDealFlowLiveAcceptance(t *testing.T) {
	dsn := os.Getenv("JOBIRA_DEALFLOW_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("DealFlow acceptance database not configured")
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

	const client uint = 2753
	const cleaner uint = 2754
	const outsider uint = 2755

	var fixtures int
	if err := db.QueryRowContext(ctx, `
        SELECT COUNT(*) FROM users
        WHERE (id = 2753 AND email = 'dealflow.215e.client@example.invalid')
           OR (id = 2754 AND email = 'dealflow.215e.cleaner@example.invalid')
           OR (id = 2755 AND email = 'dealflow.215e.outsider@example.invalid')
    `).Scan(&fixtures); err != nil {
		t.Fatal(err)
	}

	if fixtures != 3 {
		t.Fatal("Acceptance identities do not match")
	}

	repo := NewSQLRepository(db)

	offer := func(attempt int, amount int64) OfferRequest {
		return OfferRequest{
			ExpectedAttempt: attempt,
			UpsertRateAgreementRequest: bookings.UpsertRateAgreementRequest{
				AmountPence:   amount,
				Currency:      "GBP",
				RateType:      "hourly",
				PaymentMethod: "bank_transfer",
			},
		}
	}

	requireError := func(err, expected error) {
		t.Helper()
		if !errors.Is(err, expected) {
			t.Fatalf("expected %v, got %v", expected, err)
		}
	}

	t.Run("01_unauthorized_access", func(t *testing.T) {
		_, err := repo.GetHistory(ctx, 166, outsider)
		requireError(err, ErrForbidden)

		_, _, err = repo.SubmitOffer(
			ctx, 166, outsider, offer(0, 1500),
		)
		requireError(err, ErrForbidden)
	})

	t.Run("02_minimum_hourly_rate", func(t *testing.T) {
		_, _, err := repo.SubmitOffer(
			ctx, 166, client, offer(0, 1249),
		)
		requireError(err, ErrMinimumRate)
	})

	t.Run("03_open_private_conversation", func(t *testing.T) {
		first, err := repo.OpenConversation(ctx, 166, client)
		if err != nil {
			t.Fatal(err)
		}

		second, err := repo.OpenConversation(ctx, 166, cleaner)
		if err != nil {
			t.Fatal(err)
		}

		if first.ConversationID == 0 ||
			first.ConversationID != second.ConversationID {
			t.Fatal("Conversation identity mismatch")
		}

		_, err = repo.OpenConversation(ctx, 166, outsider)
		requireError(err, ErrForbidden)
	})

	t.Run("04_four_offer_acceptance", func(t *testing.T) {
		actors := []uint{client, cleaner, client, cleaner}
		amounts := []int64{1250, 1700, 1450, 1550}

		for i, actor := range actors {
			n, o, err := repo.SubmitOffer(
				ctx, 166, actor, offer(i, amounts[i]),
			)
			if err != nil {
				t.Fatal(err)
			}

			if n.AttemptCount != i+1 ||
				o.AttemptNumber != i+1 ||
				o.AmountPence != amounts[i] {
				t.Fatal("Incorrect offer persistence")
			}

			if i == 0 {
				_, _, err := repo.SubmitOffer(
					ctx, 166, cleaner, offer(0, 1600),
				)
				requireError(err, ErrStaleAttempt)

				_, _, err = repo.SubmitOffer(
					ctx, 166, client, offer(1, 1600),
				)
				requireError(err, ErrWrongTurn)
			}
		}

		_, _, err := repo.SubmitOffer(
			ctx, 166, client, offer(4, 1500),
		)
		requireError(err, ErrAttemptLimit)

		n, err := repo.Decide(ctx, 166, client, DecisionRequest{
			ExpectedAttempt: 4,
			Accept:          true,
		})
		if err != nil {
			t.Fatal(err)
		}

		if n.Status != StatusAccepted ||
			n.AcceptedAttempt == nil ||
			*n.AcceptedAttempt != 4 {
			t.Fatal("Acceptance state incorrect")
		}

		_, _, err = repo.SubmitOffer(
			ctx, 166, cleaner, offer(4, 1800),
		)
		requireError(err, ErrNegotiationClosed)
	})

	t.Run("05_final_rejection_no_restart", func(t *testing.T) {
		actors := []uint{client, cleaner, client, cleaner}
		amounts := []int64{1300, 1800, 1400, 1700}

		for i, actor := range actors {
			_, _, err := repo.SubmitOffer(
				ctx, 167, actor, offer(i, amounts[i]),
			)
			if err != nil {
				t.Fatal(err)
			}
		}

		n, err := repo.Decide(ctx, 167, client, DecisionRequest{
			ExpectedAttempt: 4,
			Accept:          false,
		})
		if err != nil {
			t.Fatal(err)
		}

		if n.Status != StatusRejected {
			t.Fatal("Rejection state incorrect")
		}

		_, _, err = repo.SubmitOffer(
			ctx, 167, client, offer(0, 1600),
		)
		requireError(err, ErrNegotiationClosed)
	})

	t.Run("06_history_and_chat_events", func(t *testing.T) {
		for _, applicationID := range []uint{166, 167} {
			history, err := repo.GetHistory(
				ctx, applicationID, client,
			)
			if err != nil {
				t.Fatal(err)
			}

			if len(history.Offers) != 4 ||
				history.RemainingAttempts != 0 ||
				history.CanOffer ||
				history.CanDecide {
				t.Fatal("Incorrect resolved history")
			}

			var events int
			err = db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM messages m
                JOIN conversations c ON c.id = m.conversation_id
                WHERE c.application_id = $1
                  AND m.message_type = 'system'
            `, applicationID).Scan(&events)

			if err != nil {
				t.Fatal(err)
			}

			if events != 5 {
				t.Fatalf("expected five chat events, got %d", events)
			}
		}
	})
}
