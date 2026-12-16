package dealflow

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
)

func TestDealFlowScheduledHandover(t *testing.T) {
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

	var fixtures int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        JOIN users c ON c.id = j.client_id
        JOIN users p ON p.id = a.cleaner_id
        WHERE a.id = 168
          AND j.id = 684
          AND a.status = 'pending'
          AND c.id = 2753
          AND p.id = 2754
          AND c.email = 'dealflow.215e.client@example.invalid'
          AND p.email = 'dealflow.215e.cleaner@example.invalid'
          AND j.title = '215E DealFlow Scheduled Acceptance'
          AND NOT EXISTS (
              SELECT 1 FROM dealflow_negotiations n
              WHERE n.application_id = a.id
          )
    `).Scan(&fixtures)

	if err != nil {
		t.Fatal(err)
	}

	if fixtures != 1 {
		t.Fatal("Incorrect scheduled fixture state")
	}

	repo := NewSQLRepository(db)

	applicationID := uint(168)

	start := time.Now().UTC().Add(96 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	booking := &bookings.Booking{
		JobID:          684,
		ApplicationID:  &applicationID,
		ClientID:       2753,
		CleanerID:      2754,
		Status:         "pending",
		ScheduledAt:    &start,
		ScheduledEndAt: &end,
	}

	t.Run("01_early_offer_acceptance", func(t *testing.T) {
		_, _, err := repo.SubmitOffer(
			ctx, 168, 2753,
			OfferRequest{
				ExpectedAttempt: 0,
				UpsertRateAgreementRequest: bookings.UpsertRateAgreementRequest{
					AmountPence:   1600,
					Currency:      "GBP",
					RateType:      "hourly",
					PaymentMethod: "cash",
				},
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		n, err := repo.Decide(
			ctx, 168, 2754,
			DecisionRequest{
				ExpectedAttempt: 1,
				Accept:          true,
			},
		)

		if err != nil {
			t.Fatal(err)
		}

		if n.Status != StatusAccepted ||
			n.AcceptedAttempt == nil ||
			*n.AcceptedAttempt != 1 {
			t.Fatal("Early acceptance failed")
		}
	})

	t.Run("02_scheduled_booking_created", func(t *testing.T) {
		bookingRepo := bookings.NewSQLRepository(db)

		if err := bookingRepo.CreateScheduled(
			ctx, booking, 30,
		); err != nil {
			t.Fatal(err)
		}

		if booking.ID == 0 {
			t.Fatal("Scheduled booking ID missing")
		}
	})

	t.Run("03_schedule_and_agreement_preserved", func(t *testing.T) {
		var storedStart, storedEnd time.Time
		var amount int64
		var paymentMethod string
		var clientApproved, cleanerApproved sql.NullTime

		err := db.QueryRowContext(ctx, `
            SELECT b.scheduled_at,
                   b.scheduled_end_at,
                   r.amount_pence,
                   r.payment_method,
                   r.client_approved_at,
                   r.cleaner_approved_at
            FROM bookings b
            JOIN booking_rate_agreements r
              ON r.booking_id = b.id
            WHERE b.id = $1
        `, booking.ID).Scan(
			&storedStart,
			&storedEnd,
			&amount,
			&paymentMethod,
			&clientApproved,
			&cleanerApproved,
		)

		if err != nil {
			t.Fatal(err)
		}

		if !storedStart.Equal(start) ||
			!storedEnd.Equal(end) ||
			amount != 1600 ||
			paymentMethod != "cash" ||
			!clientApproved.Valid ||
			!cleanerApproved.Valid {
			t.Fatal("Scheduled agreement not preserved")
		}
	})

	t.Run("04_atomic_handover_links", func(t *testing.T) {
		var status string
		var negotiationBooking, conversationBooking uint

		err := db.QueryRowContext(ctx, `
            SELECT a.status, n.booking_id, c.booking_id
            FROM applications a
            JOIN dealflow_negotiations n
              ON n.application_id = a.id
            JOIN conversations c
              ON c.application_id = a.id
            WHERE a.id = 168
        `).Scan(
			&status,
			&negotiationBooking,
			&conversationBooking,
		)

		if err != nil {
			t.Fatal(err)
		}

		if status != "accepted" ||
			negotiationBooking != booking.ID ||
			conversationBooking != booking.ID {
			t.Fatal("Scheduled handover links incorrect")
		}
	})
}
