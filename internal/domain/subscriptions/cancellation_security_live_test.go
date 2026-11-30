package subscriptions

import (
	"context"
	"database/sql"
	"testing"
	"time"
)

func TestLiveCancellationSecurityRetrieval(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	rows, err := db.QueryContext(ctx, `
        SELECT user_id, cancel_at
        FROM user_subscriptions
        ORDER BY id
    `)

	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	count := 0
	scheduled := 0

	for rows.Next() {
		var userID uint
		var expected sql.NullTime

		if err := rows.Scan(&userID, &expected); err != nil {
			t.Fatal(err)
		}

		result, err := repo.GetByUserID(ctx, userID)

		if err != nil {
			t.Fatal(err)
		}

		if result == nil || result.UserID != userID {
			t.Fatal("subscription ownership mismatch")
		}

		if expected.Valid {
			scheduled++

			if result.CancelAt == nil ||
				!result.CancelAt.Equal(expected.Time) {
				t.Fatal("cancellation timestamp mismatch")
			}
		} else if result.CancelAt != nil {
			t.Fatal("unexpected cancellation timestamp")
		}

		count++
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if count == 0 {
		t.Fatal("no subscription records available")
	}

	t.Logf(
		"Verified %d subscription records; %d scheduled cancellations",
		count, scheduled,
	)
}

func TestLiveCancellationSecurityPlanListing(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	plans, err := repo.ListPlans(ctx)

	if err != nil {
		t.Fatal(err)
	}

	var expected int

	err = db.QueryRowContext(ctx, `
        SELECT COUNT(*)
        FROM subscription_plans
        WHERE is_active = true
    `).Scan(&expected)

	if err != nil {
		t.Fatal(err)
	}

	if expected == 0 || len(plans) != expected {
		t.Fatalf(
			"expected %d active plans, got %d",
			expected, len(plans),
		)
	}

	seen := make(map[uint]bool)

	for _, plan := range plans {
		if plan.ID == 0 || !plan.IsActive {
			t.Fatal("invalid or inactive listed plan")
		}

		if seen[plan.ID] {
			t.Fatal("duplicate listed plan")
		}

		seen[plan.ID] = true

		var role, family string
		var price int

		err := db.QueryRowContext(ctx, `
            SELECT role_type, plan_type, price_pence
            FROM subscription_plans
            WHERE id = $1
        `, plan.ID).Scan(&role, &family, &price)

		if err != nil {
			t.Fatal(err)
		}

		if plan.RoleType != role ||
			plan.PlanType != family ||
			plan.PricePence != price {
			t.Fatal("plan column alignment mismatch")
		}
	}

	t.Logf("Verified %d active subscription plans", len(plans))
}

func TestLiveCancellationSecurityFamilies(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	rows, err := db.QueryContext(ctx, `
        SELECT id,
            COALESCE(
                is_active AND (
                    (role_type = 'cleaner' AND
                        plan_type IN ('solo', 'duo', 'small_team'))
                    OR (role_type = 'company' AND plan_type = 'company')
                    OR (role_type = 'recruiter' AND plan_type = 'recruiter')
                    OR (role_type = 'client' AND plan_type = 'household')
                ),
                false
            )
        FROM subscription_plans
        ORDER BY id
    `)

	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	count := 0
	eligible := 0
	blocked := 0

	for rows.Next() {
		var planID uint
		var expected bool

		if err := rows.Scan(&planID, &expected); err != nil {
			t.Fatal(err)
		}

		plan, err := repo.GetPlanByID(ctx, planID)

		if err != nil {
			t.Fatal(err)
		}

		if eligibleEntitlementPlan(plan) != expected {
			t.Fatalf("plan %d eligibility mismatch", planID)
		}

		if expected {
			eligible++
		} else {
			blocked++
		}

		count++
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if count == 0 || eligible == 0 || blocked == 0 {
		t.Fatal("insufficient eligible and ineligible plan coverage")
	}

	t.Logf(
		"Verified %d plans: %d eligible, %d blocked",
		count, eligible, blocked,
	)
}

func TestLiveCancellationSecurityEntitlements(t *testing.T) {
	db := newLiveSubscriptionRetrievalDB(t)
	repo := NewSQLRepository(db)
	service := NewService(repo)

	ctx, cancel := context.WithTimeout(
		context.Background(), 20*time.Second,
	)
	defer cancel()

	rows, err := db.QueryContext(ctx, `
        SELECT us.user_id,
            COALESCE(
                sp.is_active AND (
                    (sp.role_type = 'cleaner' AND
                        sp.plan_type IN ('solo', 'duo', 'small_team'))
                    OR (sp.role_type = 'company' AND sp.plan_type = 'company')
                    OR (sp.role_type = 'recruiter' AND sp.plan_type = 'recruiter')
                    OR (sp.role_type = 'client' AND sp.plan_type = 'household')
                )
                AND (
                    us.cancel_at IS NULL
                    OR us.cancel_at > (NOW() AT TIME ZONE 'UTC')
                )
                AND (
                    (us.status = 'active' AND
                        us.current_period_end > (NOW() AT TIME ZONE 'UTC'))
                    OR
                    (us.status = 'trial' AND
                        us.trial_ends_at > (NOW() AT TIME ZONE 'UTC'))
                ),
                false
            )
        FROM user_subscriptions us
        JOIN subscription_plans sp ON sp.id = us.plan_id
        ORDER BY us.id
    `)

	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	count := 0
	allowed := 0
	denied := 0

	for rows.Next() {
		var userID uint
		var expected bool

		if err := rows.Scan(&userID, &expected); err != nil {
			t.Fatal(err)
		}

		result, err := service.GetEntitlements(ctx, userID)

		if err != nil {
			t.Fatal(err)
		}

		if result == nil {
			t.Fatal("missing entitlement response")
		}

		if (result.IsActive || result.IsTrial) != expected {
			t.Fatalf("user %d effective access mismatch", userID)
		}

		if !expected {
			if result.CanApply ||
				result.CanPostJob ||
				result.PostingIncluded ||
				result.AnalyticsEnabled ||
				result.TeamManagement ||
				result.RecruitmentTools ||
				result.JobPulseEnabled ||
				result.RebookingEnabled ||
				result.MyCleanersEnabled ||
				result.CompanyProfile ||
				result.SharedTeamProfile ||
				result.ApplicantManagement {
				t.Fatal("ineligible subscription retained benefits")
			}

			if result.ApplicationLimit != 0 ||
				result.JobPostLimit != 0 ||
				result.IncludePermanentSeats != 0 ||
				result.ExtraPermanentSeatPricePence != 0 {
				t.Fatal("ineligible subscription retained allowances")
			}

			denied++
		} else {
			allowed++
		}

		count++
	}

	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}

	if count == 0 {
		t.Fatal("no subscription entitlements verified")
	}

	t.Logf(
		"Verified %d subscriptions: %d allowed, %d denied",
		count, allowed, denied,
	)
}
