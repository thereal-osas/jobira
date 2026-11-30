package billing

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func setRecoverySecurityDeadline(
	t *testing.T,
	repo *SQLRepository,
	deadline time.Time,
) {
	t.Helper()

	result, err := repo.db.ExecContext(
		context.Background(),
		`UPDATE user_subscriptions
         SET cancel_at = $1
         WHERE user_id = 900001`,
		deadline,
	)

	if err != nil {
		t.Fatal(err)
	}

	affected, err := result.RowsAffected()

	if err != nil {
		t.Fatal(err)
	}

	if affected != 1 {
		t.Fatalf(
			"expected one updated subscription, got %d",
			affected,
		)
	}
}

func assertRecoverySecurityState(
	t *testing.T,
	repo *SQLRepository,
	expectedStatus string,
	expectedDeadline *time.Time,
) {
	t.Helper()

	var status string
	var deadline sql.NullTime

	err := repo.db.QueryRowContext(
		context.Background(),
		`SELECT status, cancel_at
         FROM user_subscriptions
         WHERE user_id = 900001`,
	).Scan(&status, &deadline)

	if err != nil {
		t.Fatal(err)
	}

	if status != expectedStatus {
		t.Fatalf(
			"expected status %q, got %q",
			expectedStatus,
			status,
		)
	}

	if expectedDeadline == nil {
		if deadline.Valid {
			t.Fatal("unexpected cancellation deadline")
		}

		return
	}

	if !deadline.Valid ||
		!deadline.Time.Equal(*expectedDeadline) {
		t.Fatalf(
			"expected deadline %v, got %v",
			expectedDeadline,
			deadline,
		)
	}
}
