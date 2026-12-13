package subscriptionaccess

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

type familySecurityCase struct {
	name         string
	role         interface{}
	plan         interface{}
	active       interface{}
	applications int
	jobPosts     int
	posting      bool
	expected     bool
}

func runFamilySecurityCases(
	t *testing.T,
	expression string,
	cases []familySecurityCase,
) {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_FAMILY_TEST") != "1" {
		t.Skip("live subscription family test disabled")
	}

	dsn := os.Getenv("DATABASE_URL")

	uri, err := url.Parse(dsn)
	if err != nil {
		t.Fatal("invalid database URL")
	}

	if (uri.Hostname() != "localhost" &&
		uri.Hostname() != "127.0.0.1") ||
		uri.Port() != "5433" ||
		uri.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("refusing non-local Jobira database")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	query := `
        SELECT COALESCE((` + expression + `), false)
        FROM (
            SELECT
                $1::text AS role_type,
                $2::text AS plan_type,
                $3::boolean AS is_active,
                $4::integer AS application_limit,
                $5::boolean AS posting_included,
                $6::integer AS job_post_limit
        ) sp CROSS JOIN (SELECT 'trial'::text AS status) us
    `

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var allowed bool

			err := db.QueryRowContext(
				ctx,
				query,
				tc.role,
				tc.plan,
				tc.active,
				tc.applications,
				tc.posting,
				tc.jobPosts,
			).Scan(&allowed)

			if err != nil {
				t.Fatal(err)
			}

			if allowed != tc.expected {
				t.Fatalf(
					"expected access=%v, got %v",
					tc.expected,
					allowed,
				)
			}
		})
	}
}

func TestLiveFamilySecurityValid(t *testing.T) {
	runFamilySecurityCases(t, validSubscriptionFamilySQL,
		[]familySecurityCase{
			{"solo", "cleaner", "solo", true, 999999, 999999, true, true},
			{"duo", "cleaner", "duo", true, 999999, 999999, true, true},
			{"team", "cleaner", "small_team", true, 999999, 999999, true, true},
			{"company", "company", "company", true, 999999, 999999, true, true},
			{"recruiter", "recruiter", "recruiter", true, 0, 999999, true, true},
			{"household", "client", "household", true, 0, 999999, true, true},
		},
	)
}

func TestLiveFamilySecurityInvalid(t *testing.T) {
	runFamilySecurityCases(t, validSubscriptionFamilySQL,
		[]familySecurityCase{
			{"inactive", "cleaner", "solo", false, 999999, 999999, true, false},
			{"missing_plan", "cleaner", nil, true, 999999, 999999, true, false},
			{"missing_role", nil, "solo", true, 999999, 999999, true, false},
			{"missing_active", "cleaner", "solo", nil, 999999, 999999, true, false},
			{"legacy_blank", "cleaner", "", true, 999999, 999999, true, false},
			{"wrong_cleaner_family", "cleaner", "household", true, 999999, 999999, true, false},
			{"wrong_company_family", "company", "recruiter", true, 999999, 999999, true, false},
			{"unknown_family", "unknown", "unknown", true, 999999, 999999, true, false},
		},
	)
}

func TestLiveFamilySecurityApplications(t *testing.T) {
	runFamilySecurityCases(t, cleanerPaidAccessSQL,
		[]familySecurityCase{
			{"solo", "cleaner", "solo", true, 999999, 999999, true, true},
			{"duo", "cleaner", "duo", true, 999999, 999999, true, true},
			{"team", "cleaner", "small_team", true, 999999, 999999, true, true},
			{"company", "company", "company", true, 999999, 999999, true, true},
			{"household", "client", "household", true, 999999, 999999, true, false},
			{"recruiter", "recruiter", "recruiter", true, 999999, 999999, true, false},
			{"zero_allowance", "cleaner", "solo", true, 0, 999999, true, false},
			{"inactive", "cleaner", "solo", false, 999999, 999999, true, false},
		},
	)
}

func TestLiveFamilySecurityPosting(t *testing.T) {
	runFamilySecurityCases(t, postingPaidAccessSQL,
		[]familySecurityCase{
			{"solo", "cleaner", "solo", true, 999999, 999999, true, true},
			{"duo", "cleaner", "duo", true, 999999, 999999, true, true},
			{"team", "cleaner", "small_team", true, 999999, 999999, true, true},
			{"company", "company", "company", true, 999999, 999999, true, true},
			{"household", "client", "household", true, 0, 999999, true, true},
			{"recruiter", "recruiter", "recruiter", true, 0, 999999, true, true},
			{"posting_disabled", "cleaner", "solo", true, 999999, 999999, false, false},
			{"inactive", "company", "company", false, 999999, 999999, true, false},
			{"zero_posting_allowance", "cleaner", "solo", true, 999999, 0, true, false},
			{"negative_posting_allowance", "cleaner", "solo", true, 999999, -1, true, false},
		},
	)
}
