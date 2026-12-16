package recruitment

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
)

func TestRecruitmentIntelligenceLive(t *testing.T) {
	dsn := os.Getenv("JOBIRA_RECRUITMENT_INTELLIGENCE_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("Recruitment acceptance database not configured")
	}

	parsed, err := url.Parse(dsn)

	if err != nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		(parsed.Path != "/jobira_test" && parsed.Path != "/jobira_talent_test_20261212182541") {
		t.Fatal("Unsafe acceptance database")
	}

	ctx := context.Background()

	admin, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()

	var version int
	var dirty bool

	err = admin.QueryRowContext(ctx, `
        SELECT version,dirty FROM public.schema_migrations
    `).Scan(&version, &dirty)

	if err != nil || (version != 74 && version != 78) || dirty {
		t.Fatalf("Unexpected migration state: %d %v %v",
			version, dirty, err)
	}

	schema := fmt.Sprintf(
		"recruitment230_%d", time.Now().UnixNano(),
	)

	if _, err := admin.ExecContext(
		ctx, "CREATE SCHEMA "+schema,
	); err != nil {
		t.Fatal(err)
	}

	defer func() {
		if _, err := admin.ExecContext(
			ctx, "DROP SCHEMA "+schema+" CASCADE",
		); err != nil {
			t.Errorf("Fixture cleanup failed: %v", err)
		}
	}()

	query := parsed.Query()
	query.Set("search_path", schema)
	parsed.RawQuery = query.Encode()

	db, err := sql.Open("postgres", parsed.String())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	exec := func(statement string) {
		t.Helper()
		if _, err := db.ExecContext(ctx, statement); err != nil {
			t.Fatal(err)
		}
	}

	exec(`
        CREATE TABLE users (
            id BIGINT PRIMARY KEY,
            role TEXT NOT NULL,
            account_family TEXT NOT NULL,
            account_status TEXT NOT NULL
        );

        CREATE TABLE companies (
            id BIGINT PRIMARY KEY,
            owner_id BIGINT NOT NULL,
            name TEXT NOT NULL,
            account_type TEXT NOT NULL
        );

        CREATE TABLE jobs (
            id BIGINT PRIMARY KEY,
            company_id BIGINT NOT NULL,
            title TEXT NOT NULL,
            status TEXT NOT NULL,
            job_purpose TEXT NOT NULL,
            listing_type TEXT NOT NULL,
            vacancy_count INTEGER NOT NULL
        );

        CREATE TABLE applications (
            id BIGINT PRIMARY KEY,
            job_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            viewed_at TIMESTAMP,
            created_at TIMESTAMP NOT NULL
        );

        CREATE TABLE recruitment_hiring_outcomes (
            id BIGINT PRIMARY KEY,
            application_id BIGINT NOT NULL,
            job_id BIGINT NOT NULL,
            candidate_id BIGINT NOT NULL,
            hiring_company_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            confirmed_at TIMESTAMPTZ
        );

        CREATE TABLE subscription_plans (
            id BIGINT PRIMARY KEY,
            role_type TEXT NOT NULL,
            plan_type TEXT NOT NULL,
            subscription_tier TEXT NOT NULL,
            is_active BOOLEAN NOT NULL
        );

        CREATE TABLE user_subscriptions (
            id BIGINT PRIMARY KEY,
            user_id BIGINT NOT NULL,
            plan_id BIGINT NOT NULL,
            status TEXT NOT NULL,
            current_period_end TIMESTAMP NOT NULL,
            cancel_at TIMESTAMP
        );

        INSERT INTO users VALUES
            (1,'recruiter','recruiter','active'),
            (2,'recruiter','recruiter','active'),
            (3,'recruiter','recruiter','suspended'),
            (4,'company','company','active');

        INSERT INTO companies VALUES
            (10,1,'Recruitment Agency','recruiter'),
            (20,2,'Other Agency','recruiter'),
            (30,3,'Suspended Agency','recruiter'),
            (40,4,'Cleaning Company','company'),
            (50,1,'Empty Agency','recruiter');

        INSERT INTO jobs VALUES
            (101,10,'Cleaner Recruitment','open','recruitment','job',5),
            (102,10,'Team Recruitment','closed','recruitment','job',2),
            (103,10,'Office Recruitment','paused','recruitment','job',3),
            (104,10,'Cleaning Job','open','service','job',1),
            (201,20,'Other Recruitment','open','recruitment','job',8);

        INSERT INTO applications VALUES
            (1,101,1001,'accepted',NOW(),NOW()),
            (2,101,1002,'pending',NULL,NOW()),
            (3,101,1003,'rejected',NOW(),NOW()-INTERVAL '40 days'),
            (4,102,1001,'completed',NOW(),NOW()-INTERVAL '40 days'),
            (5,102,1004,'accepted',NOW(),NOW()),
            (6,103,1005,'withdrawn',NULL,NOW()),
            (7,104,1006,'accepted',NOW(),NOW()),
            (8,201,1007,'accepted',NOW(),NOW());

        INSERT INTO recruitment_hiring_outcomes VALUES
            (1,1,101,1001,10,'confirmed',NOW()),
            (2,4,102,1001,10,'confirmed',NOW()-INTERVAL '40 days'),
            (3,5,102,1004,10,'pending',NULL),
            (4,8,201,1007,20,'confirmed',NOW());

        INSERT INTO subscription_plans VALUES
            (1,'recruiter','recruiter','standard',true),
            (2,'recruiter','recruiter','premium',false);

        INSERT INTO user_subscriptions VALUES
            (1,1,1,'active',NOW()+INTERVAL '30 days',NULL);
    `)

	repo := NewSQLRepository(db)

	dashboard := func(t *testing.T) RecruitmentIntelligence {
		t.Helper()

		result, err := repo.GetRecruitmentIntelligence(ctx, 10, 1)
		if err != nil {
			t.Fatal(err)
		}

		return result
	}

	performance := func(t *testing.T) RecruitmentPerformance {
		t.Helper()

		result, err := repo.GetRecruitmentPerformance(ctx, 10, 1)
		if err != nil {
			t.Fatal(err)
		}

		return result
	}

	t.Run("01_owner_dashboard", func(t *testing.T) {
		result := dashboard(t)

		if result.OwnerID != 1 ||
			result.TotalListings != 3 ||
			result.OpenListings != 1 ||
			result.ClosedListings != 1 ||
			result.PausedListings != 1 {
			t.Fatalf("Incorrect dashboard: %+v", result)
		}
	})

	t.Run("02_workspace_privacy", func(t *testing.T) {
		for _, ids := range [][2]uint{
			{10, 2}, {20, 1}, {30, 3}, {40, 4},
		} {
			_, err := repo.GetRecruitmentIntelligence(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrHiringForbidden) {
				t.Fatalf("Unauthorized dashboard: %v %v", ids, err)
			}

			_, err = repo.GetRecruitmentPerformance(
				ctx, ids[0], ids[1],
			)

			if !errors.Is(err, ErrHiringForbidden) {
				t.Fatalf("Unauthorized performance: %v %v", ids, err)
			}
		}
	})

	t.Run("03_applicant_pipeline", func(t *testing.T) {
		result := dashboard(t)

		if result.TotalApplications != 6 ||
			result.UniqueApplicants != 5 ||
			result.ViewedApplications != 4 ||
			result.AcceptedApplications != 2 ||
			result.ApplicationPipeline["accepted"] != 2 ||
			result.ApplicationPipeline["completed"] != 1 ||
			result.ApplicationPipeline["pending"] != 1 ||
			result.ApplicationPipeline["rejected"] != 1 ||
			result.ApplicationPipeline["withdrawn"] != 1 {
			t.Fatalf("Incorrect pipeline: %+v", result)
		}
	})

	t.Run("04_confirmed_hiring_outcomes", func(t *testing.T) {
		result := dashboard(t)

		if result.ConfirmedHires != 2 {
			t.Fatalf("Incorrect confirmed hires: %+v", result)
		}
	})

	t.Run("05_multiple_vacancy_capacity", func(t *testing.T) {
		result := performance(t)

		if result.TotalVacancies != 10 ||
			result.FilledVacancies != 3 ||
			result.RemainingVacancies != 7 ||
			result.OpenRemainingVacancies != 4 ||
			result.FullyAllocatedListings != 1 {
			t.Fatalf("Incorrect vacancy capacity: %+v", result)
		}
	})

	t.Run("06_individual_listing_progress", func(t *testing.T) {
		result := performance(t)

		if len(result.Listings) != 3 {
			t.Fatalf("Incorrect listing count: %+v", result)
		}

		for _, listing := range result.Listings {
			if listing.JobID == 102 &&
				(listing.FilledVacancies != 2 ||
					listing.RemainingVacancies != 0 ||
					listing.ConfirmedHires != 1) {
				t.Fatalf("Incorrect closed listing: %+v", listing)
			}
		}
	})

	t.Run("07_conversion_and_recent_activity", func(t *testing.T) {
		result := performance(t)

		if result.TotalApplications != 6 ||
			result.ConfirmedHires != 2 ||
			result.VacancyFillPercent != 30 ||
			result.ApplicationToHirePercent < 33.33 ||
			result.ApplicationToHirePercent > 33.34 ||
			result.ApplicationsLast30Days != 4 ||
			result.ConfirmedHiresLast30Days != 1 {
			t.Fatalf("Incorrect conversion or activity: %+v", result)
		}
	})

	t.Run("08_empty_workspace", func(t *testing.T) {
		result, err := repo.GetRecruitmentIntelligence(ctx, 50, 1)

		if err != nil ||
			result.TotalListings != 0 ||
			result.TotalApplications != 0 ||
			result.ConfirmedHires != 0 ||
			result.ApplicationPipeline == nil {
			t.Fatalf("Incorrect empty dashboard: %+v %v", result, err)
		}

		p, err := repo.GetRecruitmentPerformance(ctx, 50, 1)

		if err != nil ||
			p.TotalVacancies != 0 ||
			p.VacancyFillPercent != 0 ||
			p.ApplicationToHirePercent != 0 ||
			p.Listings == nil {
			t.Fatalf("Incorrect empty performance: %+v %v", p, err)
		}
	})

	t.Run("09_standard_owner_entitlement", func(t *testing.T) {
		if err := repo.AuthorizeRecruitmentIntelligence(
			ctx, 10, 1,
		); err != nil {
			t.Fatalf("Paid recruiter denied: %v", err)
		}

		if err := repo.AuthorizeRecruitmentIntelligence(
			ctx, 10, 2,
		); !errors.Is(err, ErrHiringForbidden) {
			t.Fatalf("Non-owner entitlement: %v", err)
		}
	})

	t.Run("10_disabled_paid_plan_retains_entitlement", func(t *testing.T) {
		exec(`
            UPDATE user_subscriptions
            SET plan_id = 2
            WHERE id = 1
        `)

		if err := repo.AuthorizeRecruitmentIntelligence(
			ctx, 10, 1,
		); err != nil {
			t.Fatalf("Existing paid Premium denied: %v", err)
		}
	})
}
