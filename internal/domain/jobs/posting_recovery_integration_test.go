package jobs_test

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/billing"
	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	"github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func postingRecoveryService(db *sql.DB) *jobs.Service {
	return jobs.NewService(
		jobs.NewSQLRepository(db),
		usage.NewService(usage.NewSQLRepository(db)),
		subscriptionaccess.NewService(
			subscriptionaccess.NewSQLRepository(db),
		),
	)
}

func createPostingRecoveryJob(
	t *testing.T,
	service *jobs.Service,
	expectedStatus string,
) *jobs.Job {
	t.Helper()

	job, err := service.Create(
		context.Background(),
		7,
		jobs.CreateJobRequest{
			Title:       "Posting recovery fixture",
			Description: "Live subscription recovery test",
			Location:    "London",
			JobType:     "domestic",
			ListingType: "shift",
			JobPurpose:  "personal_cleaning",
			Budget:      50,
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if job == nil || job.ID == 0 ||
		job.Status != expectedStatus {
		t.Fatalf("unexpected job: %+v", job)
	}

	return job
}

func assertPostingRecoveryStatus(
	t *testing.T,
	db *sql.DB,
	jobID uint,
	expected string,
) {
	t.Helper()

	var status string

	err := db.QueryRow(`
        SELECT status FROM jobs
        WHERE id = $1 AND client_id = 7
    `, jobID).Scan(&status)

	if err != nil || status != expected {
		t.Fatalf(
			"job status=%s expected=%s error=%v",
			status, expected, err,
		)
	}
}

func seedPostingRecoveryPayment(
	t *testing.T,
	db *sql.DB,
	jobID uint,
	status string,
) {
	t.Helper()

	postingFailureExec(t, db, `
        INSERT INTO job_posting_payments (
            job_id, user_id, job_type,
            amount_pence, currency, status,
            stripe_checkout_session_id,
            stripe_payment_intent_id,
            created_at, updated_at
        )
        VALUES (
            $1, 7, 'domestic',
            500, 'gbp', $2::varchar,
            'cs_posting_recovery_fixture',
            CASE WHEN $2::varchar = 'paid'
                THEN 'pi_posting_recovery_fixture'
                ELSE NULL
            END,
            NOW(), NOW()
        )
    `, jobID, status)
}

func renewPostingRecovery(
	t *testing.T,
	db *sql.DB,
	start, end time.Time,
) {
	t.Helper()

	err := billing.NewSQLRepository(db).
		RenewUserSubscriptionWithPlan(
			context.Background(),
			"cus_posting_fixture",
			"sub_posting_fixture",
			start,
			end,
			100,
			"price_posting_fixture",
		)

	if err != nil {
		t.Fatal(err)
	}
}

func TestLivePostingRecovery_UnpaidRejected(t *testing.T) {
	db := preparePostingFailure(t, 5, 2)
	markPostingFailure(t, db)

	service := postingRecoveryService(db)
	job := createPostingRecoveryJob(
		t, service, "pending_payment",
	)

	published, err := service.PublishPaidJob(
		context.Background(), job.ID,
	)

	if published != nil ||
		!errors.Is(err, jobs.ErrPaidPublicationRequired) {
		t.Fatalf("unexpected publication: %+v error=%v",
			published, err)
	}

	assertPostingRecoveryStatus(
		t, db, job.ID, "pending_payment",
	)
	assertPostingFailureCounters(t, db, 5, 2, 1)

	seedPostingRecoveryPayment(t, db, job.ID, "pending")

	published, err = service.PublishPaidJob(
		context.Background(), job.ID,
	)

	if published != nil ||
		!errors.Is(err, jobs.ErrPaidPublicationRequired) {
		t.Fatalf("pending payment accepted: %+v error=%v",
			published, err)
	}

	assertPostingRecoveryStatus(
		t, db, job.ID, "pending_payment",
	)
	assertPostingFailureCounters(t, db, 5, 2, 1)
}

func TestLivePostingRecovery_PaidPublication(t *testing.T) {
	db := preparePostingFailure(t, 5, 2)
	markPostingFailure(t, db)

	service := postingRecoveryService(db)
	job := createPostingRecoveryJob(
		t, service, "pending_payment",
	)

	assertPostingFailureCounters(t, db, 5, 2, 1)

	seedPostingRecoveryPayment(t, db, job.ID, "paid")

	published, err := service.PublishPaidJob(
		context.Background(), job.ID,
	)

	if err != nil || published == nil ||
		published.Status != "open" {
		t.Fatalf("publication=%+v error=%v", published, err)
	}

	assertPostingRecoveryStatus(t, db, job.ID, "open")
	assertPostingFailureCounters(t, db, 6, 3, 1)
	assertPostingFailureAccess(
		t, db, "past_due", false, false, 6, 3,
	)
}

func TestLivePostingRecovery_PublicationReplay(t *testing.T) {
	db := preparePostingFailure(t, 5, 2)
	markPostingFailure(t, db)

	service := postingRecoveryService(db)
	job := createPostingRecoveryJob(
		t, service, "pending_payment",
	)

	seedPostingRecoveryPayment(t, db, job.ID, "paid")

	for i := 0; i < 6; i++ {
		published, err := service.PublishPaidJob(
			context.Background(), job.ID,
		)

		if err != nil || published == nil ||
			published.Status != "open" {
			t.Fatalf("replay %d: publication=%+v error=%v",
				i, published, err)
		}

		assertPostingRecoveryStatus(t, db, job.ID, "open")
		assertPostingFailureCounters(t, db, 6, 3, 1)
	}

	var payments int

	err := db.QueryRow(`
        SELECT COUNT(*) FROM job_posting_payments
        WHERE job_id = $1 AND status = 'paid'
    `, job.ID).Scan(&payments)

	if err != nil || payments != 1 {
		t.Fatalf("paid records=%d error=%v", payments, err)
	}
}

func TestLivePostingRecovery_RenewalPreservesHistory(t *testing.T) {
	db := preparePostingFailure(t, 5, 2)
	markPostingFailure(t, db)

	service := postingRecoveryService(db)

	previousJob := createPostingRecoveryJob(
		t, service, "pending_payment",
	)

	seedPostingRecoveryPayment(
		t, db, previousJob.ID, "paid",
	)

	if _, err := service.PublishPaidJob(
		context.Background(), previousJob.ID,
	); err != nil {
		t.Fatal(err)
	}

	assertPostingFailureCounters(t, db, 6, 3, 1)

	now := time.Now().UTC().Truncate(time.Second)
	start := now.Add(-time.Minute)
	end := now.AddDate(0, 2, 0)

	renewPostingRecovery(t, db, start, end)

	assertPostingFailureAccess(
		t, db, "active", true, true, 6, 3,
	)
	assertPostingFailureCounters(t, db, 6, 3, 1)

	subscribedJob := createPostingRecoveryJob(
		t, service, "open",
	)

	assertPostingFailureCounters(t, db, 7, 4, 2)

	for i := 0; i < 5; i++ {
		renewPostingRecovery(t, db, start, end)

		assertPostingFailureAccess(
			t, db, "active", true, true, 7, 4,
		)
		assertPostingFailureCounters(t, db, 7, 4, 2)
	}

	markPostingFailure(t, db)

	assertPostingFailureAccess(
		t, db, "past_due", false, false, 7, 4,
	)

	nextJob := createPostingRecoveryJob(
		t, service, "pending_payment",
	)

	assertPostingFailureCounters(t, db, 7, 4, 3)

	assertPostingRecoveryStatus(
		t, db, previousJob.ID, "open",
	)
	assertPostingRecoveryStatus(
		t, db, subscribedJob.ID, "open",
	)
	assertPostingRecoveryStatus(
		t, db, nextJob.ID, "pending_payment",
	)

	var subscriptions, payments int

	if err := db.QueryRow(`
        SELECT COUNT(*) FROM user_subscriptions
        WHERE user_id = 7
    `).Scan(&subscriptions); err != nil {
		t.Fatal(err)
	}

	if err := db.QueryRow(`
        SELECT COUNT(*) FROM job_posting_payments
        WHERE user_id = 7 AND status = 'paid'
    `).Scan(&payments); err != nil {
		t.Fatal(err)
	}

	if subscriptions != 1 || payments != 1 {
		t.Fatalf("subscriptions=%d payments=%d",
			subscriptions, payments)
	}
}
