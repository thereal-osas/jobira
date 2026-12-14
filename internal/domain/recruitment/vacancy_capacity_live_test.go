package recruitment

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/lib/pq"
	jobsdomain "github.com/rodrigueghenda/jobira/internal/domain/jobs"
)

func TestLiveRecruitmentVacancyCapacity(t *testing.T) {
	dsn := os.Getenv("JOBIRA_VACANCY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("vacancy acceptance disabled")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var name string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), inet_server_port(), version, dirty
        FROM schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil || (name != "jobira_test" && name != "jobira_talent_test_20261212182541") ||
		port != 5433 || (version != 69 && version != 78) || dirty {
		t.Fatalf("unsafe database: %s %d %d %v %v",
			name, port, version, dirty, err)
	}

	var users, apps []uint
	var companyID, jobID uint

	defer func() {
		cleanupCtx, stop := context.WithTimeout(
			context.Background(), 30*time.Second)
		defer stop()

		remove := func(query string, id uint) {
			if id == 0 {
				return
			}
			if _, err := db.ExecContext(cleanupCtx, query, id); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}

		for _, id := range apps {
			remove(`DELETE FROM recruitment_xp_outbox
                WHERE hiring_outcome_id IN (
                    SELECT id FROM recruitment_hiring_outcomes
                    WHERE application_id=$1
                )`, id)
			remove(`DELETE FROM recruitment_hiring_outcomes
                WHERE application_id=$1`, id)
			remove(`DELETE FROM applications WHERE id=$1`, id)
		}

		remove(`DELETE FROM jobs WHERE id=$1`, jobID)
		remove(`DELETE FROM company_members WHERE company_id=$1`, companyID)
		remove(`DELETE FROM companies WHERE id=$1`, companyID)

		for _, id := range users {
			remove(`DELETE FROM users WHERE id=$1`, id)
		}
	}()

	insert := func(query string, args ...interface{}) uint {
		t.Helper()
		var id uint
		if err := db.QueryRowContext(ctx, query, args...).Scan(&id); err != nil {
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
            VALUES ('218H Vacancy Fixture',$1,'fixture',$2,$3,'active')
            RETURNING id
        `, fmt.Sprintf("218h-vacancy-%d@example.invalid",
			time.Now().UnixNano()), role, family)

		users = append(users, id)
		return id
	}

	owner := createUser("company", "company")

	companyID = insert(`
        INSERT INTO companies (owner_id,account_type,name)
        VALUES ($1,'company','218H Vacancy Fixture')
        RETURNING id
    `, owner)

	_, err = db.ExecContext(ctx, `
        INSERT INTO company_members (company_id,user_id,role,status)
        VALUES ($1,$2,'owner','active')
    `, companyID, owner)

	if err != nil {
		t.Fatal(err)
	}

	jobID = insert(`
        INSERT INTO jobs (
            client_id,company_id,title,description,location,
            job_type,listing_type,job_purpose,budget,status,vacancy_count
        )
        VALUES (
            $1,$2,'218H Vacancy Fixture','Test only','London',
            'domestic','job','recruitment',100,'open',2
        )
        RETURNING id
    `, owner, companyID)

	for i := 0; i < 3; i++ {
		candidate := createUser("cleaner", "solo")

		app := insert(`
            INSERT INTO applications (
                job_id,cleaner_id,cover_message,status
            )
            VALUES ($1,$2,'Test only','pending')
            RETURNING id
        `, jobID, candidate)

		apps = append(apps, app)
	}

	repo := NewSQLRepository(db)
	jobRepo := jobsdomain.NewSQLRepository(db)

	var accepted []uint
	var rejected uint

	if !t.Run("concurrent_acceptance_capacity", func(t *testing.T) {
		type result struct {
			id  uint
			err error
		}

		start := make(chan struct{})
		results := make(chan result, 3)

		for _, id := range apps {
			go func(appID uint) {
				<-start
				_, err := db.ExecContext(ctx, `
                    UPDATE applications
                    SET status='accepted'
                    WHERE id=$1
                `, appID)
				results <- result{appID, err}
			}(id)
		}

		close(start)

		for i := 0; i < 3; i++ {
			r := <-results

			if r.err == nil {
				accepted = append(accepted, r.id)
				continue
			}

			var pgErr *pq.Error
			if !errors.As(r.err, &pgErr) ||
				pgErr.Code != "23514" ||
				pgErr.Constraint != "recruitment_vacancy_available" {
				t.Errorf("unexpected acceptance error: %v", r.err)
				continue
			}

			rejected = r.id
		}

		if len(accepted) != 2 || rejected == 0 {
			t.Fatalf("accepted=%d rejected=%d", len(accepted), rejected)
		}
	}) {
		return
	}

	assertVacancies := func(t *testing.T) {
		t.Helper()

		job, err := jobRepo.GetByID(ctx, jobID)
		if err != nil {
			t.Fatal(err)
		}

		if job.VacancyCount != 2 ||
			job.FilledVacancies != 2 ||
			job.RemainingVacancies != 0 ||
			job.Status != "closed" {
			t.Fatalf("unexpected vacancy state: %+v", job)
		}
	}

	t.Run("live_repository_vacancy_retrieval", func(t *testing.T) {
		assertVacancies(t)
	})

	if !t.Run("multiple_hires_after_automatic_closure", func(t *testing.T) {
		for _, id := range accepted {
			_, err := repo.ConfirmAcceptedHireWithOutbox(
				ctx, id, companyID, owner, EmploymentType("full_time"))
			if err != nil {
				t.Fatal(err)
			}
		}
	}) {
		return
	}

	t.Run("duplicate_and_unaccepted_hire_rejection", func(t *testing.T) {
		for _, id := range []uint{accepted[0], rejected} {
			_, err := repo.ConfirmAcceptedHireWithOutbox(
				ctx, id, companyID, owner, EmploymentType("full_time"))

			if !errors.Is(err, ErrHireNotConfirmable) {
				t.Fatalf("expected confirmation rejection: %v", err)
			}
		}
	})

	t.Run("confirmed_hires_and_outbox_integrity", func(t *testing.T) {
		var outcomes, events int

		err := db.QueryRowContext(ctx, `
            SELECT
                (SELECT COUNT(*)
                 FROM recruitment_hiring_outcomes
                 WHERE job_id=$1 AND status='confirmed'),
                (SELECT COUNT(*)
                 FROM recruitment_xp_outbox
                 WHERE hiring_outcome_id IN (
                     SELECT id FROM recruitment_hiring_outcomes
                     WHERE job_id=$1
                 ))
        `, jobID).Scan(&outcomes, &events)

		if err != nil || outcomes != 2 || events != 2 {
			t.Fatalf("outcomes=%d events=%d error=%v",
				outcomes, events, err)
		}

		assertVacancies(t)
	})
}
