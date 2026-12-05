package repeatbookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
)

func TestInstantRepeatBookingLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_REPEAT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("Acceptance database not configured")
	}

	target, err := url.Parse(dsn)
	if err != nil || target.Hostname() != "localhost" ||
		target.Port() != "5433" || target.Path != "/jobira_test" {
		t.Fatal("Unsafe database target")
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

	if err := db.QueryRowContext(ctx,
		"SELECT version, dirty FROM schema_migrations",
	).Scan(&version, &dirty); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" || version != 71 || dirty {
		t.Fatal("Incorrect acceptance database state")
	}

	var clientID, cleanerID, jobID, applicationID, originalID uint

	stamp := fmt.Sprintf("repeat222.%d", time.Now().UnixNano())
	clientEmail := stamp + ".client@example.invalid"
	cleanerEmail := stamp + ".cleaner@example.invalid"

	t.Cleanup(func() {
		cleanupDB, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Error(err)
			return
		}
		defer cleanupDB.Close()

		statements := []struct {
			query string
			args  []interface{}
		}{
			{"DELETE FROM repeat_booking_requests WHERE job_id=$1", []interface{}{jobID}},
			{"DELETE FROM notifications WHERE user_id IN ($1,$2)", []interface{}{clientID, cleanerID}},
			{"DELETE FROM booking_rate_agreements WHERE booking_id IN (SELECT id FROM bookings WHERE job_id=$1)", []interface{}{jobID}},
			{"DELETE FROM bookings WHERE job_id=$1", []interface{}{jobID}},
			{"DELETE FROM applications WHERE job_id=$1", []interface{}{jobID}},
			{"DELETE FROM jobs WHERE id=$1", []interface{}{jobID}},
			{"DELETE FROM users WHERE email IN ($1,$2)", []interface{}{clientEmail, cleanerEmail}},
		}

		for _, statement := range statements {
			if _, err := cleanupDB.ExecContext(ctx, statement.query, statement.args...); err != nil {
				t.Errorf("Fixture cleanup: %v", err)
			}
		}

		var remaining int
		if err := cleanupDB.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM users WHERE email IN ($1,$2)",
			clientEmail, cleanerEmail,
		).Scan(&remaining); err != nil || remaining != 0 {
			t.Errorf("Fixture cleanup incomplete: %d %v", remaining, err)
		} else {
			t.Log("Temporary acceptance accounts removed")
		}
	})

	insertUser := func(name, email, role, family string) uint {
		t.Helper()
		var id uint

		err := db.QueryRowContext(ctx, `
            INSERT INTO users (
                full_name,email,password_hash,role,
                account_family,account_status
            )
            VALUES ($1,$2,'acceptance-only',$3,$4,'active')
            RETURNING id
        `, name, email, role, family).Scan(&id)

		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	clientID = insertUser("Repeat Client", clientEmail, "client", "household")
	cleanerID = insertUser("Repeat Cleaner", cleanerEmail, "cleaner", "solo")

	if err := db.QueryRowContext(ctx, `
        INSERT INTO jobs (
            client_id,title,description,location,
            job_type,listing_type,job_purpose,status
        )
        VALUES (
            $1,$2,'Acceptance fixture','London',
            'domestic','shift','personal_cleaning','closed'
        )
        RETURNING id
    `, clientID, stamp).Scan(&jobID); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(ctx, `
        INSERT INTO applications (
            job_id,cleaner_id,cover_message,status
        )
        VALUES ($1,$2,'Acceptance fixture','accepted')
        RETURNING id
    `, jobID, cleanerID).Scan(&applicationID); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRowContext(ctx, `
        INSERT INTO bookings (
            job_id,application_id,client_id,cleaner_id,
            status,closure_status,client_confirmed_completion,
            completed_at,closed_at
        )
        VALUES (
            $1,$2,$3,$4,'closed','client_confirmed',
            true,NOW(),NOW()
        )
        RETURNING id
    `, jobID, applicationID, clientID, cleanerID).Scan(&originalID); err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)
	bookingRepo := bookings.NewSQLRepository(db)

	start := time.Now().UTC().Add(96 * time.Hour).Truncate(time.Second)
	end := start.Add(2 * time.Hour)

	input := BookAgainTransaction{
		OriginalBookingID: originalID,
		ClientID:          clientID,
		CleanerID:         cleanerID,
		JobID:             jobID,
		ApplicationID:     &applicationID,
		ScheduledAt:       start,
		ScheduledEndAt:    end,
		BufferMinutes:     30,
		Status:            "created",
		Message:           "Final acceptance",
	}

	var newID uint

	if !t.Run("01_direct_repeat_creation", func(t *testing.T) {
		request, err := repo.CreateBookAgainTransaction(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		if request == nil || request.NewBookingID == nil ||
			*request.NewBookingID == 0 {
			t.Fatal("Missing repeat booking")
		}
		newID = *request.NewBookingID
	}) {
		return
	}

	t.Run("02_historical_linkage", func(t *testing.T) {
		var count int
		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM repeat_booking_requests r
            JOIN bookings b ON b.id=r.new_booking_id
            WHERE r.original_booking_id=$1
              AND b.id=$2
              AND b.application_id=$3
              AND b.job_id=$4
              AND b.status='pending'
              AND b.provider_company_id IS NULL
              AND b.scheduled_at=$5
              AND b.scheduled_end_at=$6
        `, originalID, newID, applicationID, jobID, start, end).Scan(&count)

		if err != nil || count != 1 {
			t.Fatalf("Historical linkage: %d %v", count, err)
		}
	})

	t.Run("03_duplicate_schedule_denied", func(t *testing.T) {
		_, err := repo.CreateBookAgainTransaction(ctx, input)
		if !errors.Is(err, ErrCleanerUnavailable) {
			t.Fatalf("Expected scheduling conflict: %v", err)
		}

		var count int
		err = db.QueryRowContext(ctx,
			"SELECT COUNT(*) FROM bookings WHERE job_id=$1",
			jobID,
		).Scan(&count)

		if err != nil || count != 2 {
			t.Fatalf("Unexpected booking count: %d %v", count, err)
		}
	})

	t.Run("04_confirmation_without_agreement_denied", func(t *testing.T) {
		err := bookingRepo.ConfirmWithProvider(ctx, newID, nil)
		if !errors.Is(err, bookings.ErrAgreementNotApproved) {
			t.Fatalf("Expected missing agreement denial: %v", err)
		}
	})

	if !t.Run("05_mutual_approval_required", func(t *testing.T) {
		_, err := db.ExecContext(ctx, `
            INSERT INTO booking_rate_agreements (
                booking_id,amount_pence,currency,rate_type,
                payment_method,client_approved_at
            )
            VALUES ($1,1600,'GBP','hourly','cash',NOW())
        `, newID)

		if err != nil {
			t.Fatal(err)
		}

		err = bookingRepo.ConfirmWithProvider(ctx, newID, nil)
		if !errors.Is(err, bookings.ErrAgreementNotApproved) {
			t.Fatalf("Expected missing cleaner approval denial: %v", err)
		}

		_, err = db.ExecContext(ctx, `
            UPDATE booking_rate_agreements
            SET cleaner_approved_at=NOW()
            WHERE booking_id=$1
        `, newID)

		if err != nil {
			t.Fatal(err)
		}
	}) {
		return
	}

	if !t.Run("06_confirm_repeat_booking", func(t *testing.T) {
		if err := bookingRepo.ConfirmWithProvider(ctx, newID, nil); err != nil {
			t.Fatal(err)
		}

		var status string
		if err := db.QueryRowContext(ctx,
			"SELECT status FROM bookings WHERE id=$1", newID,
		).Scan(&status); err != nil || status != "confirmed" {
			t.Fatalf("Confirmation failed: %s %v", status, err)
		}
	}) {
		return
	}

	t.Run("07_original_booking_preserved", func(t *testing.T) {
		var status string
		var confirmed bool

		err := db.QueryRowContext(ctx, `
            SELECT status,client_confirmed_completion
            FROM bookings WHERE id=$1
        `, originalID).Scan(&status, &confirmed)

		if err != nil || status != "closed" || !confirmed {
			t.Fatalf("Original booking changed: %s %v %v", status, confirmed, err)
		}
	})

	t.Run("08_duplicate_confirmation_denied", func(t *testing.T) {
		err := bookingRepo.ConfirmWithProvider(ctx, newID, nil)
		if !errors.Is(err, bookings.ErrBookingConflict) {
			t.Fatalf("Expected duplicate confirmation denial: %v", err)
		}
	})
}
