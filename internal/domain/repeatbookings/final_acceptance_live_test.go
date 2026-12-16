package repeatbookings

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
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
		target.Port() != "5433" || target.Path != "/jobira_test" && !regexp.MustCompile(`^/jobira_talent_test_[0-9]{14}$`).MatchString(target.Path) {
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

	if database != target.Path[1:] || (version != 77 && version != 78) || dirty {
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
			{"DELETE FROM user_subscriptions WHERE user_id IN ($1,$2)", []interface{}{clientID, cleanerID}},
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

	var standardPlan, premiumPlan uint

	type repeatPlanState struct {
		id     uint
		active bool
	}

	var originalPlanStates []repeatPlanState

	planRows, err := db.QueryContext(ctx, `
        SELECT id, is_active
        FROM subscription_plans
        WHERE role_type='client'
          AND plan_type='household'
          AND subscription_tier IN ('standard','premium')
          AND billing_interval='annual'
        ORDER BY id
    `)

	if err != nil {
		t.Fatal(err)
	}

	for planRows.Next() {
		var state repeatPlanState

		if err := planRows.Scan(
			&state.id, &state.active,
		); err != nil {
			planRows.Close()
			t.Fatal(err)
		}

		originalPlanStates = append(originalPlanStates, state)
	}

	if err := planRows.Err(); err != nil {
		planRows.Close()
		t.Fatal(err)
	}

	planRows.Close()

	if len(originalPlanStates) != 2 {
		t.Fatal("Expected two existing annual household plans")
	}

	t.Cleanup(func() {
		restoreDB, err := sql.Open("postgres", dsn)
		if err != nil {
			t.Error(err)
			return
		}
		defer restoreDB.Close()

		for _, state := range originalPlanStates {
			_, err := restoreDB.ExecContext(
				context.Background(),
				`UPDATE subscription_plans
                 SET is_active=$1 WHERE id=$2`,
				state.active, state.id,
			)
			if err != nil {
				t.Errorf("Plan fixture restoration: %v", err)
			}
		}
	})

	for _, state := range originalPlanStates {
		if !state.active {
			_, err := db.ExecContext(ctx, `
                UPDATE subscription_plans
                SET is_active=TRUE
                WHERE id=$1
            `, state.id)

			if err != nil {
				t.Fatal(err)
			}
		}
	}

	findPlan := func(tier string) uint {
		t.Helper()

		var id uint

		err := db.QueryRowContext(ctx, `
            SELECT id
            FROM subscription_plans
            WHERE role_type = 'client'
              AND plan_type = 'household'
              AND subscription_tier = $1
              AND billing_interval = 'annual'
              AND is_active = TRUE
            ORDER BY id
            LIMIT 1
        `, tier).Scan(&id)

		if err != nil {
			t.Fatalf("Missing active household %s plan: %v", tier, err)
		}

		return id
	}

	standardPlan = findPlan("standard")
	premiumPlan = findPlan("premium")

	setPlan := func(t *testing.T, planID uint, expired bool) {
		t.Helper()

		periodEnd := time.Now().UTC().Add(48 * time.Hour)

		if expired {
			periodEnd = time.Now().UTC().Add(-time.Hour)
		}

		_, err := db.ExecContext(ctx, `
            INSERT INTO user_subscriptions (
                user_id, plan_id, status,
                current_period_start, current_period_end,
                updated_at
            )
            VALUES ($1,$2,'active',$3,$4,NOW())
            ON CONFLICT (user_id)
            DO UPDATE SET
                plan_id = EXCLUDED.plan_id,
                status = 'active',
                current_period_start = EXCLUDED.current_period_start,
                current_period_end = EXCLUDED.current_period_end,
                cancel_at = NULL,
                updated_at = NOW()
        `, clientID, planID,
			time.Now().UTC().Add(-72*time.Hour),
			periodEnd,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	assertBookingCount := func(t *testing.T, expected int) {
		t.Helper()

		var count int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM bookings
            WHERE job_id = $1
        `, jobID).Scan(&count)

		if err != nil || count != expected {
			t.Fatalf(
				"Booking count: expected %d, got %d: %v",
				expected, count, err,
			)
		}
	}

	if !t.Run("09_free_customer_denied", func(t *testing.T) {
		_, err := repo.CreateBookAgainTransaction(ctx, input)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Expected free customer denial: %v", err)
		}

		assertBookingCount(t, 1)
	}) {
		return
	}

	if !t.Run("10_expired_customer_denied", func(t *testing.T) {
		setPlan(t, standardPlan, true)

		_, err := repo.CreateBookAgainTransaction(ctx, input)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Expected expired customer denial: %v", err)
		}

		assertBookingCount(t, 1)
	}) {
		return
	}

	setPlan(t, standardPlan, false)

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

	t.Run("11_premium_customer_free_cleaner", func(t *testing.T) {
		setPlan(t, premiumPlan, false)

		premiumInput := input
		premiumInput.ScheduledAt = input.ScheduledAt.Add(48 * time.Hour)
		premiumInput.ScheduledEndAt = input.ScheduledEndAt.Add(48 * time.Hour)

		var subscriptions int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM user_subscriptions
            WHERE user_id = $1
        `, cleanerID).Scan(&subscriptions)

		if err != nil || subscriptions != 0 {
			t.Fatalf(
				"Cleaner must remain unsubscribed: %d %v",
				subscriptions, err,
			)
		}

		request, err := repo.CreateBookAgainTransaction(
			ctx, premiumInput,
		)

		if err != nil {
			t.Fatal(err)
		}

		if request == nil || request.NewBookingID == nil {
			t.Fatal("Premium repeat booking not created")
		}

		assertBookingCount(t, 3)
	})

	t.Run("12_expiry_preserves_confirmed_booking", func(t *testing.T) {
		setPlan(t, premiumPlan, true)

		expiredInput := input
		expiredInput.ScheduledAt = input.ScheduledAt.Add(96 * time.Hour)
		expiredInput.ScheduledEndAt = input.ScheduledEndAt.Add(96 * time.Hour)

		_, err := repo.CreateBookAgainTransaction(
			ctx, expiredInput,
		)

		if !errors.Is(err, ErrForbidden) {
			t.Fatalf("Expected new booking denial after expiry: %v", err)
		}

		assertBookingCount(t, 3)

		var status string
		var agreements int

		err = db.QueryRowContext(ctx, `
            SELECT status
            FROM bookings
            WHERE id = $1
        `, newID).Scan(&status)

		if err != nil || status != "confirmed" {
			t.Fatalf(
				"Confirmed booking not preserved: %s %v",
				status, err,
			)
		}

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM booking_rate_agreements
            WHERE booking_id = $1
              AND client_approved_at IS NOT NULL
              AND cleaner_approved_at IS NOT NULL
        `, newID).Scan(&agreements)

		if err != nil || agreements != 1 {
			t.Fatalf(
				"Existing agreement not preserved: %d %v",
				agreements, err,
			)
		}
	})
}
