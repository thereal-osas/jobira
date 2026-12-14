package bookings

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestIntegration_RecurringDealFlowFinancialProtection(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("isolated test database required")
	}

	if strings.HasPrefix(dsn, "postgres://") ||
		strings.HasPrefix(dsn, "postgresql://") {
		u, err := url.Parse(dsn)
		if err != nil ||
			(u.Hostname() != "localhost" &&
				u.Hostname() != "127.0.0.1") ||
			u.Port() != "5433" ||
			u.Path != "/jobira_test" {
			t.Fatal("unsafe test database")
		}
	} else {
		for _, pattern := range []string{
			`(?:^|\s)host=(localhost|127\.0\.0\.1)(?:\s|$)`,
			`(?:^|\s)port=5433(?:\s|$)`,
			`(?:^|\s)dbname=jobira_test(?:\s|$)`,
		} {
			if !regexp.MustCompile(pattern).MatchString(dsn) {
				t.Fatal("unsafe test database")
			}
		}
	}

	ctx := context.Background()
	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	var database string
	if err := tx.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira_test" {
		t.Fatal("unexpected database")
	}

	_, err = tx.ExecContext(ctx, `
        CREATE TEMP TABLE bookings (
            id BIGINT PRIMARY KEY,
            recurring_series_id BIGINT,
            application_id BIGINT,
            job_id BIGINT NOT NULL,
            client_id BIGINT NOT NULL,
            cleaner_id BIGINT NOT NULL
        ) ON COMMIT DROP;

        CREATE TEMP TABLE dealflow_negotiations (
            id BIGINT PRIMARY KEY,
            booking_id BIGINT,
            application_id BIGINT,
            status TEXT NOT NULL
        ) ON COMMIT DROP;

        INSERT INTO bookings VALUES
            (101, 50, 70, 10, 5, 30),
            (102, 50, 70, 10, 5, 30),
            (103, 50, 70, 10, 5, 30),
            (104, NULL, 71, 11, 5, 30),
            (105, 51, 72, 12, 5, 30),
            (106, 52, 73, 13, 5, 30),
            (107, NULL, 74, 14, 5, 30),
            (108, 53, 74, 14, 5, 30),
            (109, 54, 74, 14, 6, 30),
            (110, 55, 74, 14, 5, 31);

        INSERT INTO dealflow_negotiations VALUES
            (1, 101, 70, 'accepted'),
            (2, 105, 72, 'rejected'),
            (3, 106, 73, 'cancelled'),
            (4, 107, 74, 'accepted');
    `)
	if err != nil {
		t.Fatal(err)
	}

	source, err := os.ReadFile(
		"rate_agreement_repository_sql.go",
	)
	if err != nil {
		t.Fatal(err)
	}

	pattern := regexp.MustCompile(
		"(?s)SELECT EXISTS \\(\\s*SELECT 1\\s*" +
			"FROM dealflow_negotiations n.*?\\)\\s*`",
	)

	matches := pattern.FindAllString(string(source), -1)
	if len(matches) != 1 {
		t.Fatal("production financial guard not uniquely located")
	}

	query := strings.TrimSuffix(matches[0], "`")

	cases := []struct {
		name      string
		bookingID uint
		locked    bool
	}{
		{"original_negotiated_appointment", 101, true},
		{"second_recurring_appointment", 102, true},
		{"third_recurring_appointment", 103, true},
		{"ordinary_booking_unaffected", 104, false},
		{"rejected_negotiation_not_inherited", 105, false},
		{"cancelled_negotiation_not_inherited", 106, false},
		{"original_single_booking", 107, true},
		{"different_series_not_inherited", 108, false},
		{"different_customer_excluded", 109, false},
		{"different_cleaner_excluded", 110, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var locked bool

			err := tx.QueryRowContext(
				ctx, query, tc.bookingID,
			).Scan(&locked)

			if err != nil {
				t.Fatal(err)
			}
			if locked != tc.locked {
				t.Fatalf(
					"expected locked=%v, got %v",
					tc.locked, locked,
				)
			}
		})
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
}
