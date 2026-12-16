package auth

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"sync"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func newLiveIdentityRepository(t *testing.T) *SQLRepository {
	t.Helper()

	if os.Getenv("JOBIRA_LIVE_IDENTITY_TEST") != "1" {
		t.Skip("live identity tests disabled")
	}

	dsn := os.Getenv("JOBIRA_IDENTITY_TEST_DATABASE_URL")

	parsed, err := url.Parse(dsn)
	if err != nil ||
		parsed == nil ||
		(parsed.Scheme != "postgres" &&
			parsed.Scheme != "postgresql") ||
		parsed.Hostname() != "localhost" ||
		parsed.Port() != "5433" ||
		parsed.Path != "/jobira_identity_test" {
		t.Fatal("only isolated local identity database permitted")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		db.Close()
	})

	ctx, cancel := context.WithTimeout(
		context.Background(), 10*time.Second,
	)
	defer cancel()

	var name string
	var port int
	var version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),
               inet_server_port(),
               version,
               dirty
        FROM schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil {
		t.Fatal(err)
	}

	if name != "jobira_identity_test" ||
		port != 5433 ||
		(version != 53 && version != 61) ||
		dirty {
		t.Fatal("unsafe identity database baseline")
	}

	return NewSQLRepository(db)
}

func createLiveIdentityUser(
	t *testing.T,
	repo *SQLRepository,
	role string,
	family string,
) *User {
	t.Helper()

	ctx := context.Background()

	user := &User{
		FullName: "Identity Integration Fixture",
		Email: fmt.Sprintf(
			"identity-%d@example.invalid",
			time.Now().UnixNano(),
		),
		PasswordHash:  "integration-fixture-not-a-password",
		Role:          role,
		AccountFamily: family,
	}

	if err := repo.CreateUser(ctx, user); err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		if _, err := repo.db.ExecContext(
			context.Background(),
			"DELETE FROM users WHERE id = $1",
			user.ID,
		); err != nil {
			t.Errorf("fixture cleanup failed: %v", err)
		}
	})

	return user
}

func TestLiveLegacyIdentitySevenFamilies(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	cases := []struct {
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

	for _, tc := range cases {
		t.Run(tc.family, func(t *testing.T) {
			user := createLiveIdentityUser(
				t, repo, "user", "",
			)

			err := repo.SelectLegacyAccountFamily(
				context.Background(),
				user.ID,
				tc.role,
				tc.family,
			)

			if err != nil {
				t.Fatal(err)
			}

			saved, err := repo.GetUserByEmail(
				context.Background(), user.Email,
			)

			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != tc.role ||
				saved.AccountFamily != tc.family {
				t.Fatal("incorrect persisted identity")
			}
		})
	}
}

func TestLiveLegacyIdentityRejections(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	cases := []struct {
		name            string
		role            string
		family          string
		requestedRole   string
		requestedFamily string
		suspended       bool
	}{
		{"admin", "admin", "", "cleaner", "solo", false},
		{"cross_role", "cleaner", "", "client", "household", false},
		{"classified", "cleaner", "solo", "cleaner", "duo", false},
		{"same_family", "client", "household", "client", "household", false},
		{"suspended", "user", "", "cleaner", "solo", true},
		{"household_business", "client", "household", "client", "business_client", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			user := createLiveIdentityUser(
				t, repo, tc.role, tc.family,
			)

			if tc.suspended {
				_, err := repo.db.ExecContext(ctx, `
                    UPDATE users
                    SET account_status = 'suspended'
                    WHERE id = $1
                `, user.ID)

				if err != nil {
					t.Fatal(err)
				}
			}

			err := repo.SelectLegacyAccountFamily(
				ctx,
				user.ID,
				tc.requestedRole,
				tc.requestedFamily,
			)

			if !errors.Is(err, ErrAccountFamilyConflict) {
				t.Fatalf("expected conflict, got %v", err)
			}

			saved, err := repo.GetUserByEmail(
				ctx, user.Email,
			)

			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != tc.role ||
				saved.AccountFamily != tc.family {
				t.Fatal("rejected selection changed identity")
			}
		})
	}
}

func TestLiveLegacyIdentityBusinessRegistration(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	user := createLiveIdentityUser(
		t, repo, "client", "business_client",
	)

	saved, err := repo.GetUserByEmail(
		context.Background(), user.Email,
	)

	if err != nil {
		t.Fatal(err)
	}

	if saved.ID != user.ID ||
		saved.Role != "client" ||
		saved.AccountFamily != "business_client" {
		t.Fatal("business client registration not preserved")
	}
}

func TestLiveLegacyIdentityConcurrentSelection(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	for i := 0; i < 10; i++ {
		t.Run(fmt.Sprintf("attempt_%d", i+1), func(t *testing.T) {
			user := createLiveIdentityUser(
				t, repo, "user", "",
			)

			ctx, cancel := context.WithTimeout(
				context.Background(), 10*time.Second,
			)
			defer cancel()

			start := make(chan struct{})
			results := make(chan error, 2)

			var wg sync.WaitGroup

			for _, family := range []string{"solo", "duo"} {
				wg.Add(1)

				go func(family string) {
					defer wg.Done()
					<-start

					results <- repo.SelectLegacyAccountFamily(
						ctx, user.ID, "cleaner", family,
					)
				}(family)
			}

			close(start)
			wg.Wait()
			close(results)

			successes := 0
			conflicts := 0

			for err := range results {
				switch {
				case err == nil:
					successes++
				case errors.Is(err, ErrAccountFamilyConflict):
					conflicts++
				default:
					t.Fatalf("unexpected concurrent result: %v", err)
				}
			}

			if successes != 1 || conflicts != 1 {
				t.Fatalf(
					"successes=%d conflicts=%d",
					successes, conflicts,
				)
			}

			saved, err := repo.GetUserByEmail(
				ctx, user.Email,
			)

			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != "cleaner" ||
				(saved.AccountFamily != "solo" &&
					saved.AccountFamily != "duo") {
				t.Fatal("invalid concurrent identity result")
			}
		})
	}
}
