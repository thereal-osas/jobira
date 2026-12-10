package adminaudit

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func openLiveAuditDB(t *testing.T) *sql.DB {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_AUDIT_TEST") != "1" {
		t.Skip("live administrative audit tests disabled")
	}

	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		t.Fatal("DATABASE_URL is required")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	if err := db.PingContext(ctx); err != nil {
		t.Fatal(err)
	}

	var database string

	if err := db.QueryRowContext(
		ctx,
		"SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if database != "jobira" {
		t.Fatal("unexpected database:", database)
	}

	return db
}

func TestLiveAuditRecordAndRollback(t *testing.T) {
	db := openLiveAuditDB(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()

	action := "integration.audit." +
		time.Now().UTC().Format("20060102150405.000000000")

	entry := Entry{
		AdminUserID: 99,
		Action:      action,
		TargetType:  "integration_test",
		TargetID:    100,
		Reason:      "Live audit transaction validation",
		PreviousState: map[string]string{
			"status": "active",
		},
		NewState: map[string]string{
			"status": "suspended",
		},
	}

	if err := Record(ctx, tx, entry); err != nil {
		t.Fatal(err)
	}

	var id, adminID, targetID uint
	var reason, previous, current string

	err = tx.QueryRowContext(ctx, `
        SELECT id, admin_user_id, target_id, reason,
               previous_state->>'status',
               new_state->>'status'
        FROM admin_audit_logs
        WHERE action = $1
    `, action).Scan(
		&id,
		&adminID,
		&targetID,
		&reason,
		&previous,
		&current,
	)

	if err != nil {
		t.Fatal(err)
	}

	if id == 0 ||
		adminID != 99 ||
		targetID != 100 ||
		reason != entry.Reason ||
		previous != "active" ||
		current != "suspended" {
		t.Fatal("unexpected persisted audit data")
	}

	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}

	var count int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM admin_audit_logs
        WHERE action = $1
    `, action).Scan(&count)

	if err != nil {
		t.Fatal(err)
	}

	if count != 0 {
		t.Fatal("audit record survived transaction rollback")
	}
}

func TestLiveAuditDatabaseConstraints(t *testing.T) {
	db := openLiveAuditDB(t)

	ctx, cancel := context.WithTimeout(
		context.Background(),
		15*time.Second,
	)
	defer cancel()

	cases := []struct {
		name  string
		query string
	}{
		{
			name: "invalid administrator",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type, target_id)
                VALUES (0, 'test', 'user', 1)
            `,
		},
		{
			name: "empty action",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type, target_id)
                VALUES (1, ' ', 'user', 1)
            `,
		},
		{
			name: "invalid JSON state",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type,
                     target_id, previous_state)
                VALUES (1, 'test', 'user', 1, '[]'::jsonb)
            `,
		},
		{
			name: "invalid target",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type, target_id)
                VALUES (1, 'test', 'user', 0)
            `,
		},
		{
			name: "empty target type",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type, target_id)
                VALUES (1, 'test', ' ', 1)
            `,
		},
		{
			name: "oversized reason",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type,
                     target_id, reason)
                VALUES (1, 'test', 'user', 1, repeat('x', 2001))
            `,
		},
		{
			name: "invalid new state",
			query: `
                INSERT INTO admin_audit_logs
                    (admin_user_id, action, target_type,
                     target_id, new_state)
                VALUES (1, 'test', 'user', 1, '[]'::jsonb)
            `,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tx.Rollback()

			_, err = tx.ExecContext(ctx, tc.query)

			if err == nil {
				t.Fatal("invalid audit record was accepted")
			}

			state, ok := err.(interface {
				SQLState() string
			})

			if !ok || state.SQLState() != "23514" {
				t.Fatalf("expected check constraint violation, got %v", err)
			}
		})
	}
}
