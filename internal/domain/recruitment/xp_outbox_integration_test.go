package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func openRecruitmentTestDB(t *testing.T) *sql.DB {
	t.Helper()

	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL is not configured")
	}

	u, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}
	if u.Scheme != "postgres" && u.Scheme != "postgresql" {
		t.Fatal("PostgreSQL URL required")
	}
	if strings.TrimPrefix(u.Path, "/") != "jobira_test" && strings.TrimPrefix(u.Path, "/") != "jobira_talent_test_20261212182541" {
		t.Fatal("refusing to run outside jobira_test")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	db.SetMaxOpenConns(10)

	var name string
	if err := db.QueryRow("SELECT current_database()").Scan(&name); err != nil {
		t.Fatal(err)
	}
	if name != "jobira_test" && name != "jobira_talent_test_20261212182541" {
		t.Fatalf("unexpected database: %s", name)
	}
	return db
}

type recruitmentFixture struct {
	db          *sql.DB
	ownerID     int64
	candidateID int64
	companyID   int64
	jobIDs      []int64
	appIDs      []int64
	outcomeIDs  []int64
	outboxIDs   []int64
}

func newRecruitmentFixture(t *testing.T, db *sql.DB) *recruitmentFixture {
	t.Helper()
	f := &recruitmentFixture{db: db}

	insertUser := func(label, role, family string) int64 {
		t.Helper()
		var id int64
		email := fmt.Sprintf(
			"recruitment-%s-%d@example.invalid",
			label, time.Now().UnixNano(),
		)
		err := db.QueryRow(`
			INSERT INTO users (full_name, email, password_hash, role, account_family, account_status)
			VALUES ($1, $2, 'integration-test', $3, $4, 'active')
			RETURNING id
		`, label, email, role, family).Scan(&id)
		if err != nil {
			t.Fatal(err)
		}
		return id
	}

	f.ownerID = insertUser("owner", "company", "company")
	f.candidateID = insertUser("candidate", "cleaner", "solo")

	err := db.QueryRow(`
		INSERT INTO companies (owner_id, name, account_type)
		VALUES ($1, 'Recruitment Integration Test', 'company')
		RETURNING id
	`, f.ownerID).Scan(&f.companyID)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		// Remove children before their referenced parents.
		for _, id := range f.outboxIDs {
			if _, err := db.Exec(
				"DELETE FROM recruitment_xp_outbox WHERE id = $1", id,
			); err != nil {
				t.Errorf("cleanup outbox: %v", err)
			}
		}
		for _, id := range f.outcomeIDs {
			if _, err := db.Exec(
				"DELETE FROM recruitment_hiring_outcomes WHERE id = $1", id,
			); err != nil {
				t.Errorf("cleanup outcome: %v", err)
			}
		}
		for _, id := range f.appIDs {
			if _, err := db.Exec(
				"DELETE FROM applications WHERE id = $1", id,
			); err != nil {
				t.Errorf("cleanup application: %v", err)
			}
		}
		for _, id := range f.jobIDs {
			if _, err := db.Exec(
				"DELETE FROM jobs WHERE id = $1", id,
			); err != nil {
				t.Errorf("cleanup job: %v", err)
			}
		}
		if _, err := db.Exec(
			"DELETE FROM companies WHERE id = $1", f.companyID,
		); err != nil {
			t.Errorf("cleanup company: %v", err)
		}
		for _, id := range []int64{f.candidateID, f.ownerID} {
			if _, err := db.Exec(
				"DELETE FROM users WHERE id = $1", id,
			); err != nil {
				t.Errorf("cleanup user: %v", err)
			}
		}
	})

	return f
}

func (f *recruitmentFixture) addEvent(t *testing.T) int64 {
	t.Helper()

	var jobID, appID, outcomeID, outboxID int64

	err := f.db.QueryRow(`
		INSERT INTO jobs (
			client_id, company_id, title, description,
			location, job_type, listing_type, job_purpose
		)
		VALUES (
			$1, $2, 'Integration Job', 'Recruitment test',
			'London', 'domestic', 'job', 'recruitment'
		)
		RETURNING id
	`, f.ownerID, f.companyID).Scan(&jobID)
	if err != nil {
		t.Fatal(err)
	}
	f.jobIDs = append(f.jobIDs, jobID)

	err = f.db.QueryRow(`
		INSERT INTO applications (
			job_id, cleaner_id, cover_message, status
		)
		VALUES ($1, $2, 'Integration test', 'accepted')
		RETURNING id
	`, jobID, f.candidateID).Scan(&appID)
	if err != nil {
		t.Fatal(err)
	}
	f.appIDs = append(f.appIDs, appID)

	err = f.db.QueryRow(`
		INSERT INTO recruitment_hiring_outcomes (
			application_id, job_id, hiring_company_id,
			candidate_id, employment_type, status,
			confirmed_by, confirmed_at
		)
		VALUES (
			$1, $2, $3, $4,
			'full_time', 'confirmed', $5, NOW()
		)
		RETURNING id
	`, appID, jobID, f.companyID, f.candidateID, f.ownerID).
		Scan(&outcomeID)
	if err != nil {
		t.Fatal(err)
	}
	f.outcomeIDs = append(f.outcomeIDs, outcomeID)

	err = f.db.QueryRow(`
		INSERT INTO recruitment_xp_outbox (
			hiring_outcome_id, hiring_company_id, candidate_id
		)
		VALUES ($1, $2, $3)
		RETURNING id
	`, outcomeID, f.companyID, f.candidateID).Scan(&outboxID)
	if err != nil {
		t.Fatal(err)
	}
	f.outboxIDs = append(f.outboxIDs, outboxID)

	return outboxID
}

func TestIntegrationRecruitmentXPOutbox(t *testing.T) {
	db := openRecruitmentTestDB(t)
	f := newRecruitmentFixture(t, db)
	repo := NewSQLRepository(db)
	ctx := context.Background()

	t.Run("pending claim and completion", func(t *testing.T) {
		id := f.addEvent(t)

		item, err := repo.ClaimNext(ctx, time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		if item == nil || int64(item.ID) != id {
			t.Fatalf("unexpected claim: %+v", item)
		}
		if item.Attempts != 1 ||
			int64(item.HiringCompanyID) != f.companyID ||
			int64(item.CandidateID) != f.candidateID {
			t.Fatalf("incorrect claimed data: %+v", item)
		}

		if err := repo.MarkCompleted(ctx, *item); err != nil {
			t.Fatal(err)
		}

		var status string
		err = db.QueryRow(
			"SELECT status FROM recruitment_xp_outbox WHERE id = $1",
			id,
		).Scan(&status)
		if err != nil || status != "completed" {
			t.Fatalf("status=%q error=%v", status, err)
		}
	})

	t.Run("failed claim and scheduled retry", func(t *testing.T) {
		id := f.addEvent(t)
		item, err := repo.ClaimNext(ctx, time.Minute)
		if err != nil || item == nil {
			t.Fatalf("claim: %+v, %v", item, err)
		}
		if int64(item.ID) != id {
			t.Fatalf("wrong event: %d", item.ID)
		}

		if err := repo.MarkFailed(ctx, *item, "temporary failure"); err != nil {
			t.Fatal(err)
		}

		var status string
		var next time.Time
		err = db.QueryRow(`
			SELECT status, next_attempt_at
			FROM recruitment_xp_outbox WHERE id = $1
		`, id).Scan(&status, &next)
		if err != nil || status != "pending" || !next.After(time.Now()) {
			t.Fatalf("retry status=%s next=%v err=%v", status, next, err)
		}

		item, err = repo.ClaimNext(ctx, time.Minute)
		if err != nil || item != nil {
			t.Fatalf("premature retry: %+v, %v", item, err)
		}
	})

	t.Run("expired lease and stale worker", func(t *testing.T) {
		id := f.addEvent(t)
		first, err := repo.ClaimNext(ctx, time.Minute)
		if err != nil || first == nil {
			t.Fatalf("first claim: %+v, %v", first, err)
		}

		_, err = db.Exec(`
			UPDATE recruitment_xp_outbox
			SET locked_until = NOW() - INTERVAL '1 second'
			WHERE id = $1
		`, id)
		if err != nil {
			t.Fatal(err)
		}

		second, err := repo.ClaimNext(ctx, time.Minute)
		if err != nil || second == nil {
			t.Fatalf("reclaim: %+v, %v", second, err)
		}
		if second.ID != first.ID ||
			second.Attempts != first.Attempts+1 {
			t.Fatalf("incorrect reclaim: first=%+v second=%+v", first, second)
		}

		if err := repo.MarkCompleted(ctx, *first); !errors.Is(
			err, ErrXPOutboxClaimLost,
		) {
			t.Fatalf("stale worker should lose claim: %v", err)
		}

		if err := repo.MarkCompleted(ctx, *second); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("concurrent claims", func(t *testing.T) {
		id := f.addEvent(t)

		type result struct {
			item *XPOutboxItem
			err  error
		}
		results := make(chan result, 2)
		start := make(chan struct{})
		var wg sync.WaitGroup

		for i := 0; i < 2; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				item, err := repo.ClaimNext(ctx, time.Minute)
				results <- result{item, err}
			}()
		}
		close(start)
		wg.Wait()
		close(results)

		claimed := 0
		for r := range results {
			if r.err != nil {
				t.Fatal(r.err)
			}
			if r.item != nil {
				claimed++
				if int64(r.item.ID) != id {
					t.Fatalf("wrong event: %+v", r.item)
				}
				if err := repo.MarkCompleted(ctx, *r.item); err != nil {
					t.Fatal(err)
				}
			}
		}
		if claimed != 1 {
			t.Fatalf("expected one claim, got %d", claimed)
		}
	})
}
