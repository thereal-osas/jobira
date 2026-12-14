package applications

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	_ "github.com/lib/pq"
)

func TestIntegration_PersistedRightToWork(t *testing.T) {
	ctx := context.Background()
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")

	uri, err := url.Parse(dsn)
	if err != nil ||
		uri == nil ||
		(uri.Hostname() != "localhost" &&
			uri.Hostname() != "127.0.0.1") ||
		uri.Port() != "5433" ||
		uri.Path != "/jobira_test" {
		t.Fatal("isolated jobira_test database required")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	var database string
	if err := db.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil || database != "jobira_test" {
		t.Fatal("unsafe database")
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	source, err := os.ReadFile("atomic_application_sql.go")
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile("(?is)SELECT[^`]*?FROM\\s+verification_requests[^`]*?FOR SHARE")
	query := pattern.FindString(string(source))

	if query == "" ||
		!strings.Contains(query, "right_to_work") {
		t.Fatal("production credential query not found")
	}

	_, err = tx.ExecContext(ctx, `
        CREATE TEMP TABLE verification_requests (
            id BIGSERIAL PRIMARY KEY,
            user_id BIGINT NOT NULL,
            company_id BIGINT,
            verification_type TEXT NOT NULL,
            status TEXT NOT NULL,
            expires_at TIMESTAMPTZ
        ) ON COMMIT DROP;

        INSERT INTO verification_requests
            (user_id,company_id,verification_type,status,expires_at)
        VALUES
            (101,NULL,'right_to_work','approved',NOW()+INTERVAL '30 days'),
            (102,NULL,'right_to_work','approved',NOW()-INTERVAL '1 day'),
            (103,NULL,'right_to_work','pending',NOW()+INTERVAL '30 days'),
            (104,NULL,'right_to_work','rejected',NOW()+INTERVAL '30 days'),
            (105,NULL,'right_to_work','approved',NULL),
            (106,50,'right_to_work','approved',NULL),
            (107,NULL,'dbs','approved',NULL),
            (108,NULL,'right_to_work','approved',NOW()),
            (110,NULL,'right_to_work','approved',NOW()-INTERVAL '1 day'),
            (110,NULL,'right_to_work','approved',NOW()+INTERVAL '30 days');
    `)
	if err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name    string
		userID  int
		allowed bool
	}{
		{"current_personal_approval", 101, true},
		{"expired_approval", 102, false},
		{"pending_credential", 103, false},
		{"rejected_credential", 104, false},
		{"permanent_approval", 105, true},
		{"company_credential_excluded", 106, false},
		{"different_credential_excluded", 107, false},
		{"exact_expiry_boundary", 108, false},
		{"missing_credential", 109, false},
		{"renewed_credential", 110, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var id uint
			err := tx.QueryRowContext(
				ctx, query, tc.userID,
			).Scan(&id)

			if tc.allowed {
				if err != nil || id == 0 {
					t.Fatalf("expected approval: %v", err)
				}
				return
			}

			if err != sql.ErrNoRows {
				t.Fatalf("expected credential denial: %v", err)
			}
		})
	}
}
