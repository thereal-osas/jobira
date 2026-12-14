package jobs

import (
	"context"
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func newPaymentPurposeLiveDB(t *testing.T) *sql.DB {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_PAYMENT_PURPOSE_TEST") != "1" {
		t.Skip("live payment purpose tests disabled")
	}

	dsn := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")
	parsed, err := url.Parse(dsn)

	if err != nil || parsed == nil ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_talent_test_20261212182541" {
		t.Fatal("only isolated Jobira identity database permitted")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { db.Close() })

	ctx := context.Background()

	var database string
	var port int
	var version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(), inet_server_port(),
               version, dirty
        FROM schema_migrations
    `).Scan(&database, &port, &version, &dirty)

	if err != nil {
		t.Fatal(err)
	}

	if database != "jobira_talent_test_20261212182541" ||
		port != 5433 || (version != 77 && version != 78) || dirty {
		t.Fatal("isolated database safety guard failed")
	}

	return db
}

func createPaymentPurposeUser(
	t *testing.T,
	db *sql.DB,
	role string,
	family string,
) uint {
	t.Helper()

	var id uint

	err := db.QueryRow(`
        INSERT INTO users (
            full_name, email, password_hash,
            role, account_family, account_status
        )
        VALUES ($1, $2, $3, $4, NULLIF($5, ''), 'active')
        RETURNING id
    `,
		"Payment Purpose Fixture",
		fmt.Sprintf("payment-purpose-%d@example.test",
			time.Now().UnixNano()),
		"fixture-only",
		role,
		family,
	).Scan(&id)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := db.Exec(
			"DELETE FROM users WHERE id = $1", id,
		); err != nil {
			t.Errorf("fixture cleanup: %v", err)
		}
	})

	return id
}

func TestLivePaymentPurposeFamilyMatrix(t *testing.T) {
	db := newPaymentPurposeLiveDB(t)
	service := NewService(NewSQLRepository(db), nil, nil)

	families := []struct {
		role   string
		family string
	}{
		{"cleaner", "solo"},
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"client", "household"},
		{"client", "business_client"},
	}

	purposes := []struct {
		purpose  string
		category string
		listing  string
	}{
		{"personal_cleaning", "domestic", "shift"},
		{"rental_cleaning", "end_of_tenancy", "shift"},
		{"airbnb_cleaning", "airbnb", "shift"},
		{"commercial_cleaning", "commercial", "shift"},
		{"recruitment", "domestic", "job"},
	}

	for _, family := range families {
		for _, purpose := range purposes {
			t.Run(family.family+"/"+purpose.purpose, func(t *testing.T) {
				id := createPaymentPurposeUser(
					t, db, family.role, family.family,
				)

				allowed := false

				switch family.family {
				case "company":
					allowed = true
				case "household":
					allowed = purpose.purpose == "personal_cleaning"
				case "business_client":
					allowed = purpose.purpose != "recruitment"
				case "recruiter":
					allowed = purpose.purpose == "recruitment"
				}

				job := &Job{
					ID:          1,
					ClientID:    id,
					JobType:     purpose.category,
					ListingType: purpose.listing,
					JobPurpose:  purpose.purpose,
					Status:      StatusPendingPayment,
				}

				err := service.AuthorizePendingPaymentPurpose(
					context.Background(), id, job,
				)

				if allowed && err != nil {
					t.Fatalf("authorized identity rejected: %v", err)
				}

				if !allowed && err == nil {
					t.Fatal("unauthorized identity accepted")
				}
			})
		}
	}
}

func TestLivePaymentPurposeIdentityRejections(t *testing.T) {
	db := newPaymentPurposeLiveDB(t)
	service := NewService(NewSQLRepository(db), nil, nil)

	cases := []string{
		"missing_family",
		"wrong_owner",
		"missing_user",
		"missing_purpose",
		"invalid_listing",
		"already_open",
		"cancelled_context",
	}

	for _, name := range cases {
		t.Run(name, func(t *testing.T) {
			role := "client"
			family := "household"

			if name == "missing_family" {
				role = "user"
				family = ""
			}

			id := createPaymentPurposeUser(t, db, role, family)

			ctx := context.Background()

			job := &Job{
				ID:          1,
				ClientID:    id,
				JobType:     "domestic",
				ListingType: "shift",
				JobPurpose:  "personal_cleaning",
				Status:      StatusPendingPayment,
			}

			switch name {
			case "wrong_owner":
				job.ClientID = id + 1
			case "missing_user":
				id = 2147483647
				job.ClientID = id
			case "missing_purpose":
				job.JobPurpose = ""
			case "invalid_listing":
				job.ListingType = "job"
			case "already_open":
				job.Status = StatusOpen
			case "cancelled_context":
				cancelled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = cancelled
			}

			if err := service.AuthorizePendingPaymentPurpose(
				ctx, id, job,
			); err == nil {
				t.Fatal("invalid payment authorization accepted")
			}
		})
	}
}
