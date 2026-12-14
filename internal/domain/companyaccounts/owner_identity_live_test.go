package companyaccounts

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func newOwnerIdentityLiveDB(t *testing.T) *sql.DB {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_IDENTITY_TEST") != "1" {
		t.Skip("live identity validation disabled")
	}

	dsn := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")
	if dsn == "" {
		t.Fatal("missing isolated database connection")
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

	var name string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),
               inet_server_port(),
               version,
               dirty
        FROM public.schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil {
		t.Fatal(err)
	}

	if name != "jobira_identity_test" ||
		port != 5433 ||
		(version != 54 && version != 61) ||
		dirty {
		t.Fatal("unsafe isolated database")
	}

	return db
}

func createOwnerIdentityFixture(
	t *testing.T,
	db *sql.DB,
	role string,
	family string,
) uint {
	t.Helper()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		10*time.Second,
	)
	defer cancel()

	var id uint

	err := db.QueryRowContext(ctx, `
        INSERT INTO public.users (
            full_name,
            email,
            password_hash,
            role,
            account_family,
            account_status,
            created_at,
            updated_at
        )
        VALUES (
            'Ownership Security Fixture',
            $1,
            'test-only-password-hash',
            $2,
            NULLIF($3, ''),
            'active',
            NOW(),
            NOW()
        )
        RETURNING id
    `,
		fmt.Sprintf(
			"owner-security-%d@example.invalid",
			time.Now().UnixNano(),
		),
		role,
		family,
	).Scan(&id)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(
			context.Background(),
			10*time.Second,
		)
		defer cancel()

		statements := []string{
			`DELETE FROM public.company_members
             WHERE company_id IN (
                 SELECT id FROM public.companies
                 WHERE owner_id = $1
             )`,
			`DELETE FROM public.companies
             WHERE owner_id = $1`,
			`DELETE FROM public.users
             WHERE id = $1`,
		}

		for _, statement := range statements {
			if _, err := db.ExecContext(
				ctx, statement, id,
			); err != nil {
				t.Errorf("fixture cleanup: %v", err)
			}
		}
	})

	return id
}

func TestLiveCompanyOwnerIdentityMatrix(t *testing.T) {
	db := newOwnerIdentityLiveDB(t)
	repo := &SQLRepository{db: db}

	cases := []struct {
		name      string
		role      string
		family    string
		requested string
		allowed   bool
	}{
		{"duo", "cleaner", "duo", "duo", true},
		{"team", "cleaner", "small_team", "small_team", true},
		{"company", "company", "company", "company", true},
		{"solo", "cleaner", "solo", "duo", false},
		{"household", "client", "household", "company", false},
		{"business", "client", "business_client", "company", false},
		{"recruiter", "recruiter", "recruiter", "company", false},
		{"recruiter_workspace", "recruiter", "recruiter", "recruiter", true},
		{"company_to_recruiter", "company", "company", "recruiter", false},
		{"solo_to_recruiter", "cleaner", "solo", "recruiter", false},
		{"duo_to_recruiter", "cleaner", "duo", "recruiter", false},
		{"team_to_recruiter", "cleaner", "small_team", "recruiter", false},
		{"household_to_recruiter", "client", "household", "recruiter", false},
		{"business_to_recruiter", "client", "business_client", "recruiter", false},
		{"legacy_to_recruiter", "user", "", "recruiter", false},
		{"recruiter_to_duo", "recruiter", "recruiter", "duo", false},
		{"recruiter_to_team", "recruiter", "recruiter", "small_team", false},
		{"legacy", "user", "", "company", false},
		{"duo_to_team", "cleaner", "duo", "small_team", false},
		{"company_to_duo", "company", "company", "duo", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ownerID := createOwnerIdentityFixture(
				t, db, tc.role, tc.family,
			)

			ctx, cancel := context.WithTimeout(
				context.Background(),
				15*time.Second,
			)
			defer cancel()

			company := &Company{
				OwnerID:     ownerID,
				AccountType: tc.requested,
				Name:        "Live ownership security fixture",
			}

			err := repo.CreateCompanyWithOwner(
				ctx, company,
			)

			if tc.allowed {
				if err != nil {
					t.Fatal(err)
				}
				if company.ID == 0 {
					t.Fatal("missing company ID")
				}
			} else if !errors.Is(err, ErrForbidden) {
				t.Fatalf("expected forbidden, got %v", err)
			}

			var count int

			err = db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM public.companies
                WHERE owner_id = $1
            `, ownerID).Scan(&count)

			if err != nil {
				t.Fatal(err)
			}

			expected := 0
			if tc.allowed {
				expected = 1
			}

			if count != expected {
				t.Fatalf(
					"expected %d companies, got %d",
					expected, count,
				)
			}
		})
	}
}

func TestLiveCompanyOwnerClassificationLock(t *testing.T) {
	db := newOwnerIdentityLiveDB(t)
	repo := &SQLRepository{db: db}

	for i := 0; i < 10; i++ {
		t.Run(fmt.Sprintf("attempt_%02d", i+1), func(t *testing.T) {
			ownerID := createOwnerIdentityFixture(
				t, db, "user", "",
			)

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

			var lockedID uint

			err = tx.QueryRowContext(ctx, `
                SELECT id
                FROM public.users
                WHERE id = $1
                FOR UPDATE
            `, ownerID).Scan(&lockedID)

			if err != nil {
				t.Fatal(err)
			}

			_, err = tx.ExecContext(ctx, `
                UPDATE public.users
                SET role = 'client',
                    account_family = 'household'
                WHERE id = $1
            `, ownerID)

			if err != nil {
				t.Fatal(err)
			}

			result := make(chan error, 1)

			go func() {
				result <- repo.CreateCompanyWithOwner(
					ctx,
					&Company{
						OwnerID:     ownerID,
						AccountType: "company",
						Name:        "Concurrent security fixture",
					},
				)
			}()

			select {
			case err := <-result:
				t.Fatalf(
					"ownership request completed before lock release: %v",
					err,
				)
			case <-time.After(150 * time.Millisecond):
			}

			if err := tx.Commit(); err != nil {
				t.Fatal(err)
			}

			select {
			case err := <-result:
				if !errors.Is(err, ErrForbidden) {
					t.Fatalf("expected forbidden, got %v", err)
				}
			case <-ctx.Done():
				t.Fatal("ownership request did not finish")
			}

			var count int

			err = db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM public.companies
                WHERE owner_id = $1
            `, ownerID).Scan(&count)

			if err != nil {
				t.Fatal(err)
			}

			if count != 0 {
				t.Fatal("incompatible company was created")
			}
		})
	}
}
