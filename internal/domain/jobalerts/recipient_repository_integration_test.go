package jobalerts

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/lib/pq"
)

func TestIntegration_JobAlertRecipientEligibility(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("JOBIRA_TEST_DATABASE_URL not configured")
	}

	ctx := context.Background()

	adminDB, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { adminDB.Close() })

	var databaseName string
	if err := adminDB.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&databaseName); err != nil {
		t.Fatal(err)
	}

	if databaseName != "jobira_test" {
		t.Fatalf("refusing to modify database %q", databaseName)
	}

	schema := fmt.Sprintf(
		"job_alert_recipients_%d",
		time.Now().UnixNano(),
	)

	if _, err := adminDB.ExecContext(
		ctx,
		"CREATE SCHEMA "+pq.QuoteIdentifier(schema),
	); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, err := adminDB.ExecContext(
			context.Background(),
			"DROP SCHEMA IF EXISTS "+
				pq.QuoteIdentifier(schema)+" CASCADE",
		)
		if err != nil {
			t.Errorf("schema cleanup: %v", err)
		}
	})

	testDSN, err := pq.ParseURL(dsn)
	if err != nil {
		testDSN = dsn
	}
	testDSN += " search_path=" + schema

	db, err := sql.Open("postgres", testDSN)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	_, err = db.ExecContext(ctx, `
CREATE TABLE users (
id BIGINT PRIMARY KEY,
account_status TEXT NOT NULL
);

CREATE TABLE cleaner_profiles (
user_id BIGINT NOT NULL
);

CREATE TABLE companies (
id BIGINT PRIMARY KEY,
account_type VARCHAR(30)
);

CREATE TABLE company_members (
company_id BIGINT NOT NULL,
user_id BIGINT NOT NULL,
role TEXT NOT NULL,
status TEXT NOT NULL
);

CREATE TABLE job_alerts (
id BIGINT PRIMARY KEY,
user_id BIGINT NOT NULL,
location TEXT NOT NULL,
job_type TEXT NOT NULL,
minimum_budget INTEGER NOT NULL,
is_active BOOLEAN NOT NULL,
created_at TIMESTAMP NOT NULL,
updated_at TIMESTAMP NOT NULL
);
`)
	if err != nil {
		t.Fatal(err)
	}

	_, err = db.ExecContext(ctx, `
INSERT INTO users (id, account_status) VALUES
(1, 'active'),
(2, 'active'),
(3, 'active'),
(4, 'active'),
(5, 'suspended'),
(6, 'active'),
(7, 'active'),
(8, 'active'),
(9, 'active'),
(10, 'active'),
(11, 'active');

INSERT INTO cleaner_profiles (user_id) VALUES
(1), (5), (10);

INSERT INTO companies (id, account_type) VALUES
(101, 'duo'),
(102, 'small_team'),
(103, 'company'),
(104, 'company'),
(105, 'company');

INSERT INTO company_members (
company_id, user_id, role, status
) VALUES
(101, 2, 'cleaner', 'active'),
(102, 3, 'cleaner', 'active'),
(103, 4, 'cleaner', 'active'),
(104, 6, 'cleaner', 'inactive'),
(103, 8, 'owner', 'active'),
(103, 9, 'admin', 'active'),
(104, 10, 'cleaner', 'active'),
(105, 10, 'cleaner', 'active');

INSERT INTO job_alerts (
id, user_id, location, job_type,
minimum_budget, is_active,
created_at, updated_at
)
SELECT
id,
id,
'London',
'domestic',
0,
CASE WHEN id = 11 THEN FALSE ELSE TRUE END,
NOW(),
NOW()
FROM users;
`)
	if err != nil {
		t.Fatal(err)
	}

	repo := NewSQLRepository(db)

	alerts, err := repo.ListActiveForMatching(ctx)
	if err != nil {
		t.Fatal(err)
	}

	var actual []uint
	for _, alert := range alerts {
		actual = append(actual, alert.UserID)
	}

	sort.Slice(actual, func(i, j int) bool {
		return actual[i] < actual[j]
	})

	expected := []uint{1, 2, 3, 4, 10}

	if len(actual) != len(expected) {
		t.Fatalf(
			"expected recipients %v, got %v",
			expected,
			actual,
		)
	}

	for i := range expected {
		if actual[i] != expected[i] {
			t.Fatalf(
				"expected recipients %v, got %v",
				expected,
				actual,
			)
		}
	}
}
