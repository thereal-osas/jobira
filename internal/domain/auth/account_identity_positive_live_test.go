package auth

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
	"github.com/rodrigueghenda/jobira/internal/security/password"
)

func TestLiveIdentityPositiveAuthentication(t *testing.T) {
	repo := newLiveIdentityRepository(t)
	issuer := jwtsecurity.NewIssuer("isolated-identity-test-secret")
	service := NewService(repo, issuer)

	const secret = "Jobira-Identity-Test-2026!"

	hash, err := password.Hash(secret)
	if err != nil {
		t.Fatal(err)
	}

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
			ctx := context.Background()

			user := createLiveIdentityUser(
				t, repo, "user", "",
			)

			_, err := repo.db.ExecContext(ctx, `
                UPDATE users
                SET password_hash = $2
                WHERE id = $1
            `, user.ID, hash)

			if err != nil {
				t.Fatal(err)
			}

			response, err := service.Login(ctx, LoginRequest{
				Email:         user.Email,
				Password:      secret,
				AccountFamily: tc.family,
			})

			if err != nil {
				t.Fatal(err)
			}

			claims, err := issuer.Parse(response.Token)
			if err != nil {
				t.Fatal(err)
			}

			if claims.UserID != user.ID ||
				claims.Email != user.Email ||
				claims.Role != tc.role {
				t.Fatal("incorrect authenticated JWT identity")
			}

			if claims.ExpiresAt == nil ||
				!claims.ExpiresAt.Time.After(time.Now()) {
				t.Fatal("invalid token expiry")
			}

			saved, err := repo.GetUserByEmail(ctx, user.Email)
			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != tc.role ||
				saved.AccountFamily != tc.family {
				t.Fatal("incorrect persisted account identity")
			}

			subsequent, err := service.Login(ctx, LoginRequest{
				Email:    user.Email,
				Password: secret,
			})

			if err != nil {
				t.Fatal(err)
			}

			nextClaims, err := issuer.Parse(subsequent.Token)
			if err != nil {
				t.Fatal(err)
			}

			if nextClaims.UserID != user.ID ||
				nextClaims.Role != tc.role {
				t.Fatal("subsequent login lost account identity")
			}

			wrongIssuer := jwtsecurity.NewIssuer(
				"different-isolated-test-secret",
			)

			if _, err := wrongIssuer.Parse(response.Token); err == nil {
				t.Fatal("token accepted with incorrect signing secret")
			}
		})
	}
}

func createLiveIdentityPlan(
	t *testing.T,
	repo *SQLRepository,
	role string,
	family string,
) uint {
	t.Helper()

	var id uint

	err := repo.db.QueryRowContext(
		context.Background(),
		`
        INSERT INTO subscription_plans (
            name, role_type, plan_type,
            price_pence, billing_interval,
            posting_included, is_active
        )
        VALUES ($1, $2, $3, 1499, 'monthly', TRUE, TRUE)
        RETURNING id
        `,
		fmt.Sprintf("Identity fixture %d", time.Now().UnixNano()),
		role,
		family,
	).Scan(&id)

	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() {
		_, err := repo.db.ExecContext(
			context.Background(),
			"DELETE FROM subscription_plans WHERE id = $1",
			id,
		)

		if err != nil {
			t.Errorf("plan cleanup failed: %v", err)
		}
	})

	return id
}

func TestLiveIdentityBusinessSubscription(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	plan := createLiveIdentityPlan(
		t, repo, "client", "business_client",
	)

	user := createLiveIdentityUser(
		t, repo, "client", "business_client",
	)

	ctx := context.Background()

	_, err := repo.db.ExecContext(ctx, `
        INSERT INTO user_subscriptions (
            user_id, plan_id, status,
            current_period_start, current_period_end
        )
        VALUES (
            $1, $2, 'active',
            timezone('UTC', now()),
            timezone('UTC', now()) + interval '30 days'
        )
    `, user.ID, plan)

	if err != nil {
		t.Fatal(err)
	}

	var family string
	var status string
	var posting bool
	var effective bool

	err = repo.db.QueryRowContext(ctx, `
        SELECT sp.plan_type,
               us.status,
               sp.posting_included,
               us.current_period_end > timezone('UTC', now())
        FROM user_subscriptions us
        JOIN subscription_plans sp ON sp.id = us.plan_id
        WHERE us.user_id = $1
    `, user.ID).Scan(
		&family, &status, &posting, &effective,
	)

	if err != nil {
		t.Fatal(err)
	}

	if family != "business_client" ||
		status != "active" ||
		!posting ||
		!effective {
		t.Fatal("incorrect Business Client subscription state")
	}
}

func TestLiveIdentityBusinessSubscriptionIsolation(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	plan := createLiveIdentityPlan(
		t, repo, "client", "business_client",
	)

	cases := []struct {
		role   string
		family string
	}{
		{"client", "household"},
		{"cleaner", "solo"},
		{"cleaner", "duo"},
		{"cleaner", "small_team"},
		{"company", "company"},
		{"recruiter", "recruiter"},
		{"user", ""},
		{"admin", ""},
	}

	for _, tc := range cases {
		t.Run(tc.role+"_"+tc.family, func(t *testing.T) {
			user := createLiveIdentityUser(
				t, repo, tc.role, tc.family,
			)

			ctx := context.Background()

			_, err := repo.db.ExecContext(ctx, `
                INSERT INTO user_subscriptions (
                    user_id, plan_id, status,
                    current_period_start, current_period_end
                )
                VALUES (
                    $1, $2, 'active',
                    timezone('UTC', now()),
                    timezone('UTC', now()) + interval '30 days'
                )
            `, user.ID, plan)

			if err == nil {
				t.Fatal("incompatible subscription accepted")
			}

			var state interface {
				SQLState() string
			}

			if !errors.As(err, &state) ||
				state.SQLState() != "23514" {
				t.Fatalf("unexpected database error: %v", err)
			}

			var count int

			err = repo.db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM user_subscriptions
                WHERE user_id = $1
            `, user.ID).Scan(&count)

			if err != nil {
				t.Fatal(err)
			}

			if count != 0 {
				t.Fatal("rejected subscription persisted")
			}
		})
	}
}

func TestLiveIdentityCompanyEvidence(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	cases := []struct {
		name            string
		companyType     string
		requestedRole   string
		requestedFamily string
		allowed         bool
	}{
		{"matching_duo", "duo", "cleaner", "duo", false},
		{"matching_team", "small_team", "cleaner", "small_team", false},
		{"matching_company", "company", "company", "company", false},
		{"duo_to_solo", "duo", "cleaner", "solo", false},
		{"team_to_duo", "small_team", "cleaner", "duo", false},
		{"company_to_household", "company", "client", "household", false},
		{"company_to_business", "company", "client", "business_client", false},
		{"company_to_recruiter", "company", "recruiter", "recruiter", false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()

			user := createLiveIdentityUser(
				t, repo, "user", "",
			)

			var companyID uint

			err := repo.db.QueryRowContext(ctx, `
                INSERT INTO companies (
                    owner_id, name, account_type
                )
                VALUES ($1, 'Identity fixture', $2)
                RETURNING id
            `, user.ID, tc.companyType).Scan(&companyID)

			if err != nil {
				t.Fatal(err)
			}

			_, err = repo.db.ExecContext(ctx, `
                INSERT INTO company_members (
                    company_id, user_id, role, status
                )
                VALUES ($1, $2, 'owner', 'active')
            `, companyID, user.ID)

			if err != nil {
				t.Fatal(err)
			}

			err = repo.SelectLegacyAccountFamily(
				ctx, user.ID,
				tc.requestedRole,
				tc.requestedFamily,
			)

			if tc.allowed {
				if err != nil {
					t.Fatal(err)
				}
			} else {
				if !errors.Is(err, ErrAccountFamilyConflict) {
					t.Fatalf("expected company evidence conflict, got %v", err)
				}
			}

			saved, err := repo.GetUserByEmail(ctx, user.Email)
			if err != nil {
				t.Fatal(err)
			}

			if tc.allowed {
				if saved.Role != tc.requestedRole ||
					saved.AccountFamily != tc.requestedFamily {
					t.Fatal("matching identity not persisted")
				}
			} else {
				if saved.Role != "user" ||
					saved.AccountFamily != "" {
					t.Fatal("conflicting identity persisted")
				}
			}
		})
	}
}
