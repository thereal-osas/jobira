package adminaccess

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"regexp"
	"testing"

	_ "github.com/lib/pq"
)

func TestFinalAdministratorTransactionIntegration(t *testing.T) {
	dsn := os.Getenv("JOBIRA_ADMIN_TEST_DATABASE_URL")

	if dsn == "" {
		t.Skip("isolated administrator database unavailable")
	}

	parsed, err := url.Parse(dsn)

	if err != nil ||
		(parsed.Scheme != "postgres" &&
			parsed.Scheme != "postgresql") ||
		(parsed.Hostname() != "localhost" &&
			parsed.Hostname() != "127.0.0.1") ||
		parsed.Port() != "5433" ||
		!regexp.MustCompile(
			`^/jobira_admin_test_[0-9]{14}$`,
		).MatchString(parsed.Path) {
		t.Fatal("unsafe test database")
	}

	db, err := sql.Open("postgres", dsn)

	if err != nil {
		t.Fatal(err)
	}

	defer db.Close()

	ctx := context.Background()

	var database string

	if err := db.QueryRowContext(
		ctx, "SELECT current_database()",
	).Scan(&database); err != nil {
		t.Fatal(err)
	}

	if "/"+database != parsed.Path {
		t.Fatal("database identity mismatch")
	}

	repo := NewSQLRepository(db)

	var owner, restricted uint

	err = db.QueryRowContext(ctx, `
        INSERT INTO users (
            full_name, email, password_hash,
            role, account_status, created_at, updated_at
        )
        VALUES (
            'R22 Test Owner',
            'r22-owner@example.invalid',
            'isolated-test-only',
            'admin', 'active', NOW(), NOW()
        )
        RETURNING id
    `).Scan(&owner)

	if err != nil {
		t.Fatal(err)
	}

	require := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}

	t.Run("01_owner_identity", func(t *testing.T) {
		access, err := repo.Load(ctx, owner)
		require(err)

		if access.Restricted || !access.Enabled {
			t.Fatal("owner access invalid")
		}
	})

	t.Run("02_create_restricted_account", func(t *testing.T) {
		var err error

		restricted, err = repo.CreateRestricted(
			ctx, owner, CreateRequest{
				FullName: "R22 Operations Administrator",
				Email:    "r22-operations@example.invalid",
				Password: "R22-Test-Password-2026!",
				Permissions: []Permission{
					UsersRead, ReportsRead, ReportsModerate,
					MediaModerate,
				},
			},
		)

		require(err)

		if restricted == 0 || restricted == owner {
			t.Fatal("restricted account creation invalid")
		}
	})

	if restricted == 0 {
		t.Fatal("administrator fixture creation failed")
	}

	t.Run("03_disabled_by_default", func(t *testing.T) {
		access, err := repo.Load(ctx, restricted)
		require(err)

		if !access.Restricted || access.Enabled {
			t.Fatal("new restricted account must be disabled")
		}
	})

	t.Run("04_owner_activation", func(t *testing.T) {
		require(repo.UpdateRestricted(
			ctx, owner, restricted, UpdateRequest{
				Enabled: true,
				Permissions: []Permission{
					UsersRead, ReportsRead, ReportsModerate,
					MediaModerate,
				},
				Reason: "R22 acceptance activation",
			},
		))
	})

	t.Run("05_assigned_permission", func(t *testing.T) {
		access, err := repo.Load(ctx, restricted)
		require(err)

		if !access.Allows(ReportsModerate) ||
			!access.Allows(MediaModerate) {
			t.Fatal("assigned permissions unavailable")
		}
	})

	t.Run("06_unassigned_permission_denied", func(t *testing.T) {
		access, err := repo.Load(ctx, restricted)
		require(err)

		if access.Allows(JobsModerate) {
			t.Fatal("unassigned permission granted")
		}
	})

	t.Run("07_transactional_authorization", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		require(err)
		defer tx.Rollback()

		require(authorizeModeration(
			ctx, tx, restricted, ReportsModerate,
		))
	})

	t.Run("08_transactional_denial", func(t *testing.T) {
		tx, err := db.BeginTx(ctx, nil)
		require(err)
		defer tx.Rollback()

		err = authorizeModeration(
			ctx, tx, restricted, JobsModerate,
		)

		if !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("expected access denial: %v", err)
		}
	})

	t.Run("09_owner_deletion_protected", func(t *testing.T) {
		_, err := db.ExecContext(ctx,
			"DELETE FROM users WHERE id = $1", owner,
		)

		if err == nil {
			t.Fatal("owner deletion permitted")
		}
	})

	t.Run("10_permission_revocation", func(t *testing.T) {
		require(repo.UpdateRestricted(
			ctx, owner, restricted, UpdateRequest{
				Enabled:     true,
				Permissions: []Permission{UsersRead},
				Reason:      "R22 permission revocation",
			},
		))

		tx, err := db.BeginTx(ctx, nil)
		require(err)
		defer tx.Rollback()

		err = authorizeModeration(
			ctx, tx, restricted, ReportsModerate,
		)

		if !errors.Is(err, ErrAccessDenied) {
			t.Fatalf("revoked permission remained active: %v", err)
		}
	})

	t.Run("11_account_revocation", func(t *testing.T) {
		require(repo.UpdateRestricted(
			ctx, owner, restricted, UpdateRequest{
				Enabled:     false,
				Permissions: []Permission{},
				Reason:      "R22 administrator revocation",
			},
		))

		access, err := repo.Load(ctx, restricted)
		require(err)

		if access.Enabled || access.Allows(UsersRead) {
			t.Fatal("revoked administrator remained active")
		}
	})

	t.Run("12_management_audit_history", func(t *testing.T) {
		var count int

		require(db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM admin_audit_logs
            WHERE target_type = 'user'
              AND target_id = $1
        `, restricted).Scan(&count))

		if count < 4 {
			t.Fatalf("incomplete audit history: %d", count)
		}
	})
}
