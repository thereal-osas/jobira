package jobs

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

func TestLivePaidWorkspaceSecurity(t *testing.T) {
	if os.Getenv("JOBIRA_LIVE_PAID_WORKSPACE_TEST") != "1" {
		t.Skip("live paid workspace validation disabled")
	}

	dsn := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")

	parsed, err := url.Parse(dsn)
	if err != nil {
		t.Fatal(err)
	}

	if parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("only local identity database permitted")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(
		context.Background(), 180*time.Second,
	)
	defer cancel()

	var database string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), inet_server_port(),
               version, dirty
        FROM public.schema_migrations
    `).Scan(&database, &port, &version, &dirty)

	if err != nil ||
		database != "jobira_talent_test_20261212182541" ||
		port != 5433 ||
		(version != 77 && version != 78) ||
		dirty {
		t.Fatalf("unsafe database: %s %d %d %v %v",
			database, port, version, dirty, err)
	}

	type scenario struct {
		name      string
		role      string
		family    string
		status    string
		workspace string
		actor     string
		allowed   bool
	}

	cases := []scenario{
		{"household", "client", "household", "active", "", "owner", true},
		{"business", "client", "business_client", "active", "", "owner", true},
		{"solo", "cleaner", "solo", "active", "", "owner", false},
		{"duo", "cleaner", "duo", "active", "", "owner", false},
		{"small_team", "cleaner", "small_team", "active", "", "owner", false},
		{"company_personal", "company", "company", "active", "", "owner", true},
		{"recruiter_personal", "recruiter", "recruiter", "active", "", "owner", true},
		{"company_owner", "company", "company", "active", "company", "owner", true},
		{"company_admin", "company", "company", "active", "company", "admin", true},
		{"company_cleaner", "company", "company", "active", "company", "cleaner", false},
		{"company_outsider", "company", "company", "active", "company", "outsider", false},
		{"company_inactive_admin", "company", "company", "active", "company", "inactive_admin", false},
		{"company_suspended_actor", "company", "company", "active", "company", "suspended_admin", false},
		{"recruiter_owner", "recruiter", "recruiter", "active", "recruiter", "owner", true},
		{"recruiter_admin", "recruiter", "recruiter", "active", "recruiter", "admin", false},
		{"recruiter_cleaner", "recruiter", "recruiter", "active", "recruiter", "cleaner", false},
		{"recruiter_outsider", "recruiter", "recruiter", "active", "recruiter", "outsider", false},
		{"recruiter_inactive_admin", "recruiter", "recruiter", "active", "recruiter", "inactive_admin", false},
		{"recruiter_suspended_actor", "recruiter", "recruiter", "active", "recruiter", "suspended_admin", false},
		{"company_wrong_workspace", "company", "company", "active", "recruiter", "owner", false},
		{"recruiter_wrong_workspace", "recruiter", "recruiter", "active", "company", "owner", false},
		{"household_company", "client", "household", "active", "company", "owner", false},
		{"business_recruiter", "client", "business_client", "active", "recruiter", "owner", false},
		{"duo_workspace", "cleaner", "duo", "active", "duo", "owner", false},
		{"team_workspace", "cleaner", "small_team", "active", "small_team", "owner", false},
		{"suspended_company", "company", "company", "suspended", "company", "owner", false},
		{"suspended_recruiter", "recruiter", "recruiter", "suspended", "recruiter", "owner", false},
		{"suspended_household", "client", "household", "suspended", "", "owner", false},
		{"suspended_business", "client", "business_client", "suspended", "", "owner", false},
		{"legacy", "user", "", "active", "", "owner", false},
	}

	purposes := []string{
		"personal_cleaning",
		"rental_cleaning",
		"airbnb_cleaning",
		"commercial_cleaning",
		"recruitment",
	}

	for _, tc := range cases {
		for _, purpose := range purposes {
			t.Run(tc.name+"/"+purpose, func(t *testing.T) {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					t.Fatal(err)
				}
				defer tx.Rollback()

				fixtureCounter := 0
				fixtureTimestamp := time.Now().UnixNano()

				createUser := func(role, family, status string) uint {
					fixtureCounter++
					t.Helper()

					var id uint

					err := tx.QueryRowContext(ctx, `
                        INSERT INTO users (
                            full_name, email, password_hash,
                            role, account_family, account_status
                        )
                        VALUES (
                            'Paid workspace fixture',
                            $1, 'fixture', $2,
                            NULLIF($3, ''), $4
                        )
                        RETURNING id
                    `, fmt.Sprintf(
						"paid-workspace-%d-%d@example.invalid",
						fixtureTimestamp, fixtureCounter,
					), role, family, status).Scan(&id)

					if err != nil {
						t.Fatal(err)
					}

					return id
				}

				owner := createUser(
					tc.role, tc.family, tc.status,
				)

				actor := owner

				if tc.actor != "owner" {
					status := "active"

					if tc.actor == "suspended_admin" {
						status = "suspended"
					}

					actor = createUser(
						"cleaner", "solo", status,
					)
				}

				var companyID *uint

				if tc.workspace != "" {
					var id uint

					err = tx.QueryRowContext(ctx, `
                        INSERT INTO companies (
                            owner_id, account_type,
                            name, description,
                            created_at, updated_at
                        )
                        VALUES (
                            $1, $2, 'Paid fixture', '',
                            NOW(), NOW()
                        )
                        RETURNING id
                    `, owner, tc.workspace).Scan(&id)

					if err != nil {
						t.Fatal(err)
					}

					companyID = &id

					_, err = tx.ExecContext(ctx, `
                        INSERT INTO company_members (
                            company_id, user_id, role, status
                        )
                        VALUES ($1, $2, 'owner', 'active')
                    `, id, owner)

					if err != nil {
						t.Fatal(err)
					}

					if tc.actor != "owner" &&
						tc.actor != "outsider" {

						role := "admin"
						status := "active"

						if tc.actor == "cleaner" {
							role = "cleaner"
						}

						if tc.actor == "inactive_admin" {
							status = "inactive"
						}

						_, err = tx.ExecContext(ctx, `
                            INSERT INTO company_members (
                                company_id, user_id, role, status
                            )
                            VALUES ($1, $2, $3, $4)
                        `, id, actor, role, status)

						if err != nil {
							t.Fatal(err)
						}
					}
				}

				listing := "shift"

				if purpose == "recruitment" {
					listing = "job"
				}

				job := &Job{
					ClientID:    actor,
					CompanyID:   companyID,
					ListingType: listing,
					JobType:     "domestic",
					JobPurpose:  purpose,
				}

				creationAuthorizationErr := authorizeTransactionalJobPurpose(
					ctx, tx, job, job.JobPurpose,
				)

				err = tx.QueryRowContext(ctx, `
                    INSERT INTO jobs (
                        client_id, company_id, title,
                        description, location, job_type,
                        listing_type, job_purpose
                    )
                    VALUES (
                        $1, $2, 'Paid fixture',
                        'Test only', 'London', 'domestic',
                        $3, $4
                    )
                    RETURNING id
                `, actor, companyID, listing,
					purpose).Scan(&job.ID)

				if err != nil {
					t.Fatal(err)
				}

				expected := false

				if tc.allowed {
					switch tc.family {
					case "household":
						expected = purpose == "personal_cleaning"
					case "business_client":
						expected = purpose != "recruitment"
					case "company":
						expected = true
					case "recruiter":
						expected = purpose == "recruitment"
					}
				}

				if expected {
					if creationAuthorizationErr != nil {
						t.Fatalf("creation authorization rejected valid identity: %v", creationAuthorizationErr)
					}
				} else if !errors.Is(creationAuthorizationErr, ErrForbidden) {
					t.Fatalf("creation authorization expected forbidden, got %v", creationAuthorizationErr)
				}

				err = authorizePaidPublicationPurpose(
					ctx, tx, job,
				)

				if expected {
					if err != nil {
						t.Fatalf("expected authorization: %v", err)
					}
				} else if !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}

				if err := tx.Rollback(); err != nil {
					t.Fatal(err)
				}
			})
		}
	}
}
