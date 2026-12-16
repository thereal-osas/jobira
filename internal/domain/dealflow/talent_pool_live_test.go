package dealflow

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
	"time"

	_ "github.com/lib/pq"

	"github.com/rodrigueghenda/jobira/internal/domain/applications"
	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
	"github.com/rodrigueghenda/jobira/internal/domain/jobinvitations"
)

func TestLiveTalentPoolCommercialTransactions(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TALENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("isolated Talent Pool database URL required")
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}

	database := strings.TrimPrefix(u.Path, "/")

	if (u.Hostname() != "localhost" &&
		u.Hostname() != "127.0.0.1") ||
		u.Port() != "5433" ||
		!regexp.MustCompile(
			`^jobira_talent_test_[0-9]{14}$`,
		).MatchString(database) {
		t.Fatal("unsafe database target")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 120*time.Second,
	)
	defer cancel()

	var actualDatabase string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),
               inet_server_port(),
               version,dirty
        FROM schema_migrations
    `).Scan(&actualDatabase, &port, &version, &dirty)

	if err != nil ||
		actualDatabase != database ||
		port != 5433 ||
		version != 78 || dirty {
		t.Fatalf("unsafe migration state: %v", err)
	}

	var users []uint
	var companyID uint
	var jobs []uint

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 30*time.Second,
		)
		defer stop()

		remove := func(q string, id uint) {
			if id == 0 {
				return
			}
			if _, err := db.ExecContext(
				cleanup, q, id,
			); err != nil {
				t.Errorf("fixture cleanup: %v", err)
			}
		}
		for _, id := range jobs {
			remove(`
                UPDATE dealflow_negotiations
                SET status='cancelled',
                    accepted_attempt=NULL,
                    booking_id=NULL,
                    resolved_at=NOW(),
                    updated_at=NOW()
                WHERE application_id IN (
                    SELECT id FROM applications
                    WHERE job_id=$1
                )
                AND status='accepted'
            `, id)
			remove(`
                DELETE FROM dealflow_offers
                WHERE negotiation_id IN (
                    SELECT n.id
                    FROM dealflow_negotiations n
                    JOIN applications a
                    ON a.id=n.application_id
                    WHERE a.job_id=$1
                )
            `, id)

			remove(`
                DELETE FROM dealflow_negotiations
                WHERE application_id IN (
                    SELECT id FROM applications
                    WHERE job_id=$1
                )
            `, id)

			remove(`
                DELETE FROM conversations
                WHERE application_id IN (
                    SELECT id FROM applications
                    WHERE job_id=$1
                )
            `, id)

			remove(`DELETE FROM jobs WHERE id=$1`, id)
		}

		remove(`
            DELETE FROM company_talent_pool
            WHERE company_id=$1
        `, companyID)

		remove(`
            DELETE FROM company_members
            WHERE company_id=$1
        `, companyID)

		remove(`DELETE FROM companies WHERE id=$1`, companyID)

		for _, id := range users {
			remove(`DELETE FROM notifications WHERE user_id=$1`, id)
			remove(`DELETE FROM user_subscriptions WHERE user_id=$1`, id)
			remove(`DELETE FROM users WHERE id=$1`, id)
		}
	}()

	exec := func(q string, args ...interface{}) {
		t.Helper()
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}

	insert := func(q string, args ...interface{}) uint {
		t.Helper()
		var id uint
		if err := db.QueryRowContext(
			ctx, q, args...,
		).Scan(&id); err != nil {
			t.Fatal(err)
		}
		return id
	}

	createUser := func(role, family string) uint {
		id := insert(`
            INSERT INTO users (
                full_name,email,password_hash,
                role,account_family,account_status
            )
            VALUES (
                '234R Commercial Fixture',
                $1,'fixture',$2,$3,'active'
            )
            RETURNING id
        `, fmt.Sprintf(
			"234r-%d-%d@example.invalid",
			time.Now().UnixNano(), len(users),
		), role, family)

		users = append(users, id)
		return id
	}

	owner := createUser("company", "company")
	cleaner := createUser("cleaner", "solo")

	companyID = insert(`
        INSERT INTO companies (
            owner_id,name,account_type
        )
        VALUES ($1,'234R Commercial Fixture','company')
        RETURNING id
    `, owner)

	exec(`
        INSERT INTO company_members (
            company_id,user_id,role,status
        )
        VALUES ($1,$2,'owner','active')
    `, companyID, owner)

	var companyPlan, cleanerPlan uint

	for _, p := range []struct {
		family string
		id     *uint
	}{
		{"company", &companyPlan},
		{"solo", &cleanerPlan},
	} {
		if err := db.QueryRowContext(ctx, `
            SELECT id FROM subscription_plans
            WHERE plan_type=$1
              AND subscription_tier='standard'
              AND billing_interval='annual'
              AND is_active=TRUE
        `, p.family).Scan(p.id); err != nil {
			t.Fatal(err)
		}
	}

	setPlan := func(userID, planID uint, eligible bool) {
		end := time.Now().UTC().Add(48 * time.Hour)
		if !eligible {
			end = time.Now().UTC().Add(-time.Hour)
		}

		exec(`
            INSERT INTO user_subscriptions (
                user_id,plan_id,status,
                current_period_start,current_period_end
            )
            VALUES ($1,$2,'active',$3,$4)
            ON CONFLICT (user_id) DO UPDATE SET
                plan_id=EXCLUDED.plan_id,
                status='active',
                current_period_start=EXCLUDED.current_period_start,
                current_period_end=EXCLUDED.current_period_end,
                cancel_at=NULL
        `, userID, planID,
			time.Now().UTC().Add(-72*time.Hour), end)
	}

	setPlan(owner, companyPlan, true)
	setPlan(cleaner, cleanerPlan, true)

	relationship := insert(`
        INSERT INTO company_talent_pool (
            company_id,cleaner_id,invited_by,
            status,responded_at
        )
        VALUES ($1,$2,$3,'accepted',NOW())
        RETURNING id
    `, companyID, cleaner, owner)

	newJob := func() uint {
		id := insert(`
            INSERT INTO jobs (
                client_id,company_id,title,
                description,location,job_type,
                budget,status,listing_type,job_purpose
            )
            VALUES (
                $1,$2,'234R Fixture',
                'Integration fixture','London','cleaning',
                10000,'open','shift','commercial_cleaning'
            )
            RETURNING id
        `, owner, companyID)

		jobs = append(jobs, id)
		return id
	}

	inviteRepo := jobinvitations.NewSQLRepository(db)
	appRepo := applications.NewSQLRepository(db)
	dealRepo := NewSQLRepository(db)
	bookingRepo := bookings.NewSQLRepository(db)

	invite := func(jobID uint) error {
		return inviteRepo.Create(ctx, &jobinvitations.JobInvitation{
			JobID:             jobID,
			ClientID:          owner,
			CleanerID:         cleaner,
			TalentPoolEntryID: &relationship,
			Status:            "sent",
			Message:           "234R fixture",
		})
	}

	newApplication := func(jobID uint) *applications.Application {
		return &applications.Application{
			JobID:        jobID,
			CleanerID:    cleaner,
			CoverMessage: "Available for cleaning",
			ProposedRate: 1500,
		}
	}

	apply := func(a *applications.Application) error {
		return appRepo.CreateWithApplicationUsage(
			ctx, a,
			func(context.Context, *sql.Tx, uint) error {
				return nil
			},
		)
	}

	provenance := func(t *testing.T, id uint, want bool) {
		t.Helper()
		var entry sql.NullInt64

		if err := db.QueryRowContext(ctx, `
            SELECT talent_pool_entry_id
            FROM applications WHERE id=$1
        `, id).Scan(&entry); err != nil {
			t.Fatal(err)
		}

		if entry.Valid != want ||
			(want && uint(entry.Int64) != relationship) {
			t.Fatalf("unexpected provenance: %+v", entry)
		}
	}

	require := func(t *testing.T, got, want error) {
		t.Helper()
		if want == nil {
			if got != nil {
				t.Fatal(got)
			}
			return
		}

		if !errors.Is(got, want) {
			t.Fatalf("expected %v, got %v", want, got)
		}
	}

	offer := func(applicationID, actorID uint, attempt int) error {
		req := OfferRequest{
			ExpectedAttempt: attempt,
			UpsertRateAgreementRequest: bookings.UpsertRateAgreementRequest{
				AmountPence:   1500,
				Currency:      "GBP",
				RateType:      "hourly",
				PaymentMethod: "cash",
			},
		}

		_, _, err := dealRepo.SubmitOffer(
			ctx, applicationID, actorID, req,
		)
		return err
	}

	attributedJob := newJob()
	var attributedApp *applications.Application
	var ordinaryApp *applications.Application

	if !t.Run("01_eligible_invitation", func(t *testing.T) {
		require(t, invite(attributedJob), nil)

		var id uint
		if err := db.QueryRowContext(ctx, `
            SELECT talent_pool_entry_id
            FROM job_invitations
            WHERE job_id=$1 AND cleaner_id=$2
        `, attributedJob, cleaner).Scan(&id); err != nil {
			t.Fatal(err)
		}
		if id != relationship {
			t.Fatal("invitation provenance missing")
		}
	}) {
		return
	}

	if !t.Run("02_ineligible_cleaner_invitation", func(t *testing.T) {
		setPlan(cleaner, cleanerPlan, false)
		require(t, invite(newJob()), jobinvitations.ErrForbidden)
		setPlan(cleaner, cleanerPlan, true)
	}) {
		return
	}

	if !t.Run("03_expired_company_invitation", func(t *testing.T) {
		setPlan(owner, companyPlan, false)
		require(t, invite(newJob()), jobinvitations.ErrForbidden)
		setPlan(owner, companyPlan, true)
	}) {
		return
	}

	if !t.Run("04_atomic_application_provenance", func(t *testing.T) {
		attributedApp = newApplication(attributedJob)
		require(t, apply(attributedApp), nil)
		provenance(t, attributedApp.ID, true)
	}) {
		return
	}

	if !t.Run("05_ordinary_marketplace_preserved", func(t *testing.T) {
		setPlan(cleaner, cleanerPlan, false)
		ordinaryApp = newApplication(newJob())
		require(t, apply(ordinaryApp), nil)
		provenance(t, ordinaryApp.ID, false)
		require(t, offer(ordinaryApp.ID, owner, 0), nil)
		setPlan(cleaner, cleanerPlan, true)
	}) {
		return
	}

	if !t.Run("06_structured_offer_enforcement", func(t *testing.T) {
		setPlan(cleaner, cleanerPlan, false)
		require(t, offer(attributedApp.ID, owner, 0), ErrForbidden)
		setPlan(cleaner, cleanerPlan, true)
		require(t, offer(attributedApp.ID, owner, 0), nil)
	}) {
		return
	}

	if !t.Run("07_counteroffer_enforcement", func(t *testing.T) {
		setPlan(owner, companyPlan, false)
		require(t, offer(attributedApp.ID, cleaner, 1), ErrForbidden)
		setPlan(owner, companyPlan, true)
		require(t, offer(attributedApp.ID, cleaner, 1), nil)
	}) {
		return
	}

	if !t.Run("08_direct_acceptance_enforcement", func(t *testing.T) {
		setPlan(cleaner, cleanerPlan, false)
		require(t, appRepo.UpdateStatus(
			ctx, attributedApp.ID, "accepted",
		), applications.ErrForbidden)

		var status string
		if err := db.QueryRowContext(ctx, `
            SELECT status FROM applications WHERE id=$1
        `, attributedApp.ID).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != "pending" {
			t.Fatalf("unexpected application status: %s", status)
		}
		setPlan(cleaner, cleanerPlan, true)
	}) {
		return
	}

	if !t.Run("09_dealflow_decision_protection", func(t *testing.T) {
		setPlan(cleaner, cleanerPlan, false)

		_, err := dealRepo.Decide(
			ctx, attributedApp.ID, owner,
			DecisionRequest{ExpectedAttempt: 2, Accept: true},
		)
		require(t, err, ErrForbidden)

		_, err = dealRepo.Decide(
			ctx, attributedApp.ID, owner,
			DecisionRequest{ExpectedAttempt: 2, Accept: false},
		)
		require(t, err, nil)

		setPlan(cleaner, cleanerPlan, true)
	}) {
		return
	}

	if !t.Run("10_booking_provenance_bypass", func(t *testing.T) {
		jobID := newJob()
		require(t, invite(jobID), nil)

		b := &bookings.Booking{
			JobID:           jobID,
			ClientID:        owner,
			CleanerID:       cleaner,
			HiringCompanyID: &companyID,
			Status:          "pending",
		}

		require(t, bookingRepo.Create(ctx, b), bookings.ErrForbidden)

		var count int
		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM bookings WHERE job_id=$1
        `, jobID).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 0 {
			t.Fatal("denied booking persisted")
		}
	}) {
		return
	}

	var existingBooking uint

	if !t.Run("11_subscription_restoration", func(t *testing.T) {
		jobID := newJob()
		require(t, invite(jobID), nil)

		a := newApplication(jobID)
		require(t, apply(a), nil)

		setPlan(cleaner, cleanerPlan, false)

		require(t, offer(a.ID, owner, 0), ErrForbidden)

		setPlan(cleaner, cleanerPlan, true)

		require(t, offer(a.ID, owner, 0), nil)

		_, err := dealRepo.Decide(
			ctx, a.ID, cleaner,
			DecisionRequest{ExpectedAttempt: 1, Accept: true},
		)
		require(t, err, nil)

		b := &bookings.Booking{
			JobID:           jobID,
			ApplicationID:   &a.ID,
			ClientID:        owner,
			CleanerID:       cleaner,
			HiringCompanyID: &companyID,
			Status:          "confirmed",
		}

		require(t, bookingRepo.Create(ctx, b), nil)
		existingBooking = b.ID

		if existingBooking == 0 {
			t.Fatal("booking ID missing")
		}
	}) {
		return
	}

	if !t.Run("13_concurrent_commercial_transactions", func(t *testing.T) {
		setPlan(owner, companyPlan, true)
		setPlan(cleaner, cleanerPlan, true)

		race := func(a, b func() error) (error, error) {
			start := make(chan struct{})
			first := make(chan error, 1)
			second := make(chan error, 1)

			go func() {
				<-start
				first <- a()
			}()

			go func() {
				<-start
				second <- b()
			}()

			close(start)
			return <-first, <-second
		}

		count := func(t *testing.T, q string, args ...interface{}) int {
			t.Helper()
			var n int
			if err := db.QueryRowContext(
				ctx, q, args...,
			).Scan(&n); err != nil {
				t.Fatal(err)
			}
			return n
		}

		oneSuccess := func(t *testing.T, a, b error) {
			t.Helper()
			if (a == nil) == (b == nil) {
				t.Fatalf(
					"expected exactly one success: %v / %v",
					a, b,
				)
			}
		}

		for iteration := 1; iteration <= 3; iteration++ {

			if !t.Run(fmt.Sprintf(
				"%02d_duplicate_invitation", iteration,
			), func(t *testing.T) {
				jobID := newJob()

				a, b := race(
					func() error { return invite(jobID) },
					func() error { return invite(jobID) },
				)

				oneSuccess(t, a, b)

				denied := a
				if denied == nil {
					denied = b
				}

				require(t, denied, jobinvitations.ErrInvitationExists)

				if count(t, `
                    SELECT COUNT(*) FROM job_invitations
                    WHERE job_id=$1 AND cleaner_id=$2
                    AND talent_pool_entry_id=$3
                `, jobID, cleaner, relationship) != 1 {
					t.Fatal("duplicate or missing invitation")
				}
			}) {
				return
			}

			if !t.Run(fmt.Sprintf(
				"%02d_duplicate_application", iteration+3,
			), func(t *testing.T) {
				jobID := newJob()
				require(t, invite(jobID), nil)

				first := newApplication(jobID)
				second := newApplication(jobID)

				a, b := race(
					func() error { return apply(first) },
					func() error { return apply(second) },
				)

				oneSuccess(t, a, b)

				denied := a
				if denied == nil {
					denied = b
				}

				require(t, denied, applications.ErrAlreadyApplied)

				if count(t, `
                    SELECT COUNT(*) FROM applications
                    WHERE job_id=$1 AND cleaner_id=$2
                    AND talent_pool_entry_id=$3
                `, jobID, cleaner, relationship) != 1 {
					t.Fatal("duplicate or missing attributed application")
				}
			}) {
				return
			}

			if !t.Run(fmt.Sprintf(
				"%02d_invitation_application_race", iteration+6,
			), func(t *testing.T) {
				jobID := newJob()
				application := newApplication(jobID)

				invitationErr, applicationErr := race(
					func() error { return invite(jobID) },
					func() error { return apply(application) },
				)

				require(t, applicationErr, nil)

				if invitationErr == nil {
					provenance(t, application.ID, true)
				} else {
					require(
						t, invitationErr,
						jobinvitations.ErrInvitationExists,
					)
					provenance(t, application.ID, false)

					if count(t, `
                        SELECT COUNT(*) FROM job_invitations
                        WHERE job_id=$1 AND cleaner_id=$2
                    `, jobID, cleaner) != 0 {
						t.Fatal("retroactive attribution persisted")
					}
				}
			}) {
				return
			}

			if !t.Run(fmt.Sprintf(
				"%02d_duplicate_booking", iteration+9,
			), func(t *testing.T) {
				jobID := newJob()
				require(t, invite(jobID), nil)

				application := newApplication(jobID)
				require(t, apply(application), nil)
				require(t, offer(application.ID, owner, 0), nil)

				_, err := dealRepo.Decide(
					ctx, application.ID, cleaner,
					DecisionRequest{
						ExpectedAttempt: 1,
						Accept:          true,
					},
				)
				require(t, err, nil)

				makeBooking := func() *bookings.Booking {
					return &bookings.Booking{
						JobID:           jobID,
						ApplicationID:   &application.ID,
						ClientID:        owner,
						CleanerID:       cleaner,
						HiringCompanyID: &companyID,
						Status:          "confirmed",
					}
				}

				first := makeBooking()
				second := makeBooking()

				a, b := race(
					func() error {
						return bookingRepo.Create(ctx, first)
					},
					func() error {
						return bookingRepo.Create(ctx, second)
					},
				)

				oneSuccess(t, a, b)

				if count(t, `
                    SELECT COUNT(*) FROM bookings
                    WHERE job_id=$1 AND cleaner_id=$2
                `, jobID, cleaner) != 1 {
					t.Fatal("duplicate or missing booking")
				}

				if count(t, `
                    SELECT COUNT(*)
                    FROM booking_rate_agreements r
                    JOIN bookings b ON b.id=r.booking_id
                    WHERE b.job_id=$1
                `, jobID) != 1 {
					t.Fatal("duplicate or missing rate agreement")
				}
			}) {
				return
			}
		}
	}) {
		return
	}

	t.Run("12_existing_booking_protection", func(t *testing.T) {
		setPlan(cleaner, cleanerPlan, false)
		setPlan(owner, companyPlan, false)

		require(t, bookingRepo.UpdateStatus(
			ctx, existingBooking, "in_progress",
		), nil)

		require(t, bookingRepo.Complete(
			ctx, existingBooking, "completed",
		), nil)

		var status string
		if err := db.QueryRowContext(ctx, `
            SELECT status FROM bookings WHERE id=$1
        `, existingBooking).Scan(&status); err != nil {
			t.Fatal(err)
		}
		if status != "completed" {
			t.Fatalf("unexpected booking status: %s", status)
		}

		var count int
		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM booking_rate_agreements
            WHERE booking_id=$1
        `, existingBooking).Scan(&count); err != nil {
			t.Fatal(err)
		}
		if count != 1 {
			t.Fatal("existing agreement was not preserved")
		}
	})
}
