package dealflow

import (
	"context"
	"database/sql"
	"errors"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
)

func TestDealFlowLiveHandover(t *testing.T) {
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

	if err := db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM applications a
        JOIN jobs j ON j.id = a.job_id
        JOIN dealflow_negotiations n ON n.application_id = a.id
        JOIN users c ON c.id = j.client_id
        JOIN users p ON p.id = a.cleaner_id
        WHERE c.email = 'dealflow.215e.client@example.invalid'
          AND p.email = 'dealflow.215e.cleaner@example.invalid'
          AND n.booking_id IS NULL
          AND (
            (a.id = 166 AND j.id = 682 AND n.status = 'accepted')
            OR
            (a.id = 167 AND j.id = 683 AND n.status = 'rejected')
          )
    `).Scan(&fixtures); err != nil {
		t.Fatal(err)
	}

	if fixtures != 2 {
		t.Fatal("Unexpected acceptance fixture state")
	}

	repo := bookings.NewSQLRepository(db)

	acceptedApplication := uint(166)
	rejectedApplication := uint(167)

	accepted := &bookings.Booking{
		JobID:         682,
		ApplicationID: &acceptedApplication,
		ClientID:      2753,
		CleanerID:     2754,
		Status:        "pending",
	}

	rejected := &bookings.Booking{
		JobID:         683,
		ApplicationID: &rejectedApplication,
		ClientID:      2753,
		CleanerID:     2754,
		Status:        "pending",
	}

	t.Run("01_rejected_booking_blocked", func(t *testing.T) {
		err := repo.Create(ctx, rejected)

		if !errors.Is(err, bookings.ErrBookingConflict) {
			t.Fatalf("expected booking conflict, got %v", err)
		}

		if rejected.ID != 0 {
			t.Fatal("Rejected booking exposed persisted ID")
		}

		var count int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM bookings
            WHERE job_id = 683 AND cleaner_id = 2754
        `).Scan(&count); err != nil {
			t.Fatal(err)
		}

		if count != 0 {
			t.Fatal("Rejected negotiation created a booking")
		}
	})

	t.Run("02_scheduled_rejection_blocked", func(t *testing.T) {
		start := time.Now().UTC().Add(72 * time.Hour)
		end := start.Add(2 * time.Hour)

		rejected.ScheduledAt = &start
		rejected.ScheduledEndAt = &end

		err := repo.CreateScheduled(ctx, rejected, 30)

		if !errors.Is(err, bookings.ErrBookingConflict) {
			t.Fatalf("expected booking conflict, got %v", err)
		}

		if rejected.ID != 0 {
			t.Fatal("Rejected scheduled booking persisted")
		}
	})

	t.Run("03_accepted_booking_created", func(t *testing.T) {
		if err := repo.Create(ctx, accepted); err != nil {
			t.Fatal(err)
		}

		if accepted.ID == 0 {
			t.Fatal("Booking ID missing")
		}
	})

	t.Run("04_agreed_terms_preserved", func(t *testing.T) {
		var amount int64
		var currency, rateType, paymentMethod string
		var clientApproved, cleanerApproved sql.NullTime

		err := db.QueryRowContext(ctx, `
            SELECT amount_pence, currency, rate_type,
                   payment_method, client_approved_at,
                   cleaner_approved_at
            FROM booking_rate_agreements
            WHERE booking_id = $1
        `, accepted.ID).Scan(
			&amount, &currency, &rateType,
			&paymentMethod, &clientApproved,
			&cleanerApproved,
		)

		if err != nil {
			t.Fatal(err)
		}

		if amount != 1550 ||
			currency != "GBP" ||
			rateType != "hourly" ||
			paymentMethod != "bank_transfer" ||
			!clientApproved.Valid ||
			!cleanerApproved.Valid {
			t.Fatal("Accepted agreement was not preserved")
		}
	})

	t.Run("05_application_and_chat_linked", func(t *testing.T) {
		var applicationStatus string
		var negotiationBooking, conversationBooking uint

		err := db.QueryRowContext(ctx, `
            SELECT a.status, n.booking_id, c.booking_id
            FROM applications a
            JOIN dealflow_negotiations n ON n.application_id = a.id
            JOIN conversations c ON c.application_id = a.id
            WHERE a.id = 166
        `).Scan(
			&applicationStatus,
			&negotiationBooking,
			&conversationBooking,
		)

		if err != nil {
			t.Fatal(err)
		}

		if applicationStatus != "accepted" ||
			negotiationBooking != accepted.ID ||
			conversationBooking != accepted.ID {
			t.Fatal("Booking handover links incorrect")
		}
	})

	t.Run("06_duplicate_booking_blocked", func(t *testing.T) {
		duplicate := *accepted
		duplicate.ID = 0
		duplicate.CreatedAt = time.Time{}
		duplicate.UpdatedAt = time.Time{}

		err := repo.Create(ctx, &duplicate)

		if !errors.Is(err, bookings.ErrBookingExists) {
			t.Fatalf("expected duplicate rejection, got %v", err)
		}

		var count int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM bookings
            WHERE job_id = 682 AND cleaner_id = 2754
        `).Scan(&count); err != nil {
			t.Fatal(err)
		}

		if count != 1 {
			t.Fatalf("expected one booking, got %d", count)
		}
	})
}
