package favorites

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"
)

func TestLiveCompanyTalentPool(t *testing.T) {
	dsn := os.Getenv("JOBIRA_TALENT_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("talent pool acceptance disabled")
	}

	db, err := sql.Open("postgres", dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	var name string
	var port, version int
	var dirty bool

	err = db.QueryRowContext(ctx, `
        SELECT current_database(),inet_server_port(),version,dirty
        FROM schema_migrations
    `).Scan(&name, &port, &version, &dirty)

	if err != nil || name != "jobira_test" ||
		port != 5433 || version != 71 || dirty {
		t.Fatalf("unsafe database: %s %d %d %v %v",
			name, port, version, dirty, err)
	}

	var users []uint
	var companyID uint

	defer func() {
		cleanup, stop := context.WithTimeout(
			context.Background(), 30*time.Second,
		)
		defer stop()

		remove := func(query string, id uint) {
			if id == 0 {
				return
			}
			if _, err := db.ExecContext(cleanup, query, id); err != nil {
				t.Errorf("cleanup: %v", err)
			}
		}

		remove(`DELETE FROM company_talent_pool WHERE company_id=$1`, companyID)
		remove(`DELETE FROM company_members WHERE company_id=$1`, companyID)
		remove(`DELETE FROM companies WHERE id=$1`, companyID)

		for _, id := range users {
			remove(`DELETE FROM notifications WHERE user_id=$1`, id)
			remove(`DELETE FROM blocked_cleaners WHERE client_id=$1 OR cleaner_id=$1`, id)
			remove(`DELETE FROM users WHERE id=$1`, id)
		}
	}()

	insert := func(query string, args ...interface{}) uint {
		t.Helper()
		var id uint

		if err := db.QueryRowContext(ctx, query, args...).Scan(&id); err != nil {
			t.Fatal(err)
		}

		return id
	}

	createUser := func(role, family string) uint {
		id := insert(`
            INSERT INTO users (
                full_name,email,password_hash,
                role,account_family,account_status
            )
            VALUES ('219D Talent Fixture',$1,'fixture',$2,$3,'active')
            RETURNING id
        `, fmt.Sprintf("219d-talent-%d-%d@example.invalid", time.Now().UnixNano(), len(users)), role, family)

		users = append(users, id)
		return id
	}

	owner := createUser("company", "company")
	cleaner := createUser("cleaner", "solo")
	outsider := createUser("cleaner", "solo")
	admin := createUser("cleaner", "solo")
	member := createUser("cleaner", "solo")

	companyID = insert(`
        INSERT INTO companies (owner_id,name,account_type)
        VALUES ($1,'219D Talent Fixture','company')
        RETURNING id
    `, owner)

	for _, m := range []struct {
		id   uint
		role string
	}{
		{owner, "owner"},
		{admin, "admin"},
		{member, "cleaner"},
	} {
		_, err := db.ExecContext(ctx, `
            INSERT INTO company_members (
                company_id,user_id,role,status
            )
            VALUES ($1,$2,$3,'active')
        `, companyID, m.id, m.role)

		if err != nil {
			t.Fatal(err)
		}
	}

	var standardPlan, premiumPlan uint

	for _, plan := range []struct {
		tier string
		id   *uint
	}{
		{"standard", &standardPlan},
		{"premium", &premiumPlan},
	} {
		var active bool

		err := db.QueryRowContext(ctx, `
        SELECT id,is_active
        FROM subscription_plans
        WHERE plan_type='company'
          AND subscription_tier=$1
          AND billing_interval='monthly'
    `, plan.tier).Scan(plan.id, &active)

		if err != nil {
			t.Fatal(err)
		}

		planID := *plan.id
		originalActive := active

		t.Cleanup(func() {
			cleanup, stop := context.WithTimeout(
				context.Background(), 15*time.Second,
			)
			defer stop()

			restoreDB, err := sql.Open("postgres", dsn)
			if err != nil {
				t.Error(err)
				return
			}
			defer restoreDB.Close()

			if _, err := restoreDB.ExecContext(cleanup, `
            UPDATE subscription_plans
            SET is_active=$2
            WHERE id=$1
        `, planID, originalActive); err != nil {
				t.Errorf("plan restoration: %v", err)
			}
		})

		if _, err := db.ExecContext(ctx, `
        UPDATE subscription_plans
        SET is_active=true
        WHERE id=$1
    `, planID); err != nil {
			t.Fatal(err)
		}
	}

	setPlan := func(planID uint, expired bool) {
		t.Helper()

		end := time.Now().UTC().Add(30 * time.Hour)
		start := time.Now().UTC().Add(-48 * time.Hour)

		if expired {
			end = time.Now().UTC().Add(-time.Hour)
		}

		_, err := db.ExecContext(ctx, `
        INSERT INTO user_subscriptions (
            user_id,plan_id,status,
            current_period_start,current_period_end
        )
        VALUES ($1,$2,'active',$3,$4)
        ON CONFLICT (user_id) DO UPDATE SET
            plan_id=EXCLUDED.plan_id,
            status='active',
            current_period_start=EXCLUDED.current_period_start,
            current_period_end=EXCLUDED.current_period_end,
            cancel_at=NULL
    `, owner, planID, start, end)

		if err != nil {
			t.Fatal(err)
		}
	}

	setPlan(standardPlan, false)

	repo := NewTalentPoolRepository(db)
	var entry *TalentPoolEntry

	if !t.Run("owner_invitation_and_duplicate_protection", func(t *testing.T) {
		var err error

		entry, err = repo.Invite(ctx, owner, companyID, cleaner, "Join our pool")

		if err != nil || entry == nil || entry.Status != "pending" {
			t.Fatalf("invitation: %+v %v", entry, err)
		}

		_, err = repo.Invite(ctx, owner, companyID, cleaner, "Duplicate")

		if !errors.Is(err, ErrTalentConflict) {
			t.Fatalf("duplicate: %v", err)
		}
	}) {
		return
	}

	t.Run("workspace_authorization", func(t *testing.T) {
		for _, actor := range []uint{outsider, member} {
			_, err := repo.Invite(ctx, actor, companyID, cleaner, "Unauthorized")

			if !errors.Is(err, ErrTalentForbidden) {
				t.Fatalf("unauthorized invite: %v", err)
			}

			_, err = repo.List(ctx, actor, companyID)

			if !errors.Is(err, ErrTalentForbidden) {
				t.Fatalf("unauthorized list: %v", err)
			}
		}

		_, err := repo.Invite(ctx, owner, companyID, member, "Internal member")

		if !errors.Is(err, ErrTalentConflict) {
			t.Fatalf("internal member: %v", err)
		}
	})

	t.Run("recipient_only_consent", func(t *testing.T) {
		_, err := repo.Respond(ctx, outsider, entry.ID, true)

		if !errors.Is(err, ErrTalentNotFound) {
			t.Fatalf("outsider response: %v", err)
		}

		_, err = repo.Respond(ctx, owner, entry.ID, true)

		if !errors.Is(err, ErrTalentNotFound) {
			t.Fatalf("owner response: %v", err)
		}
	})

	if !t.Run("acceptance_and_mutual_membership", func(t *testing.T) {
		accepted, err := repo.Respond(ctx, cleaner, entry.ID, true)

		if err != nil || accepted == nil ||
			accepted.Status != "accepted" ||
			accepted.RespondedAt == nil {
			t.Fatalf("acceptance: %+v %v", accepted, err)
		}

		for _, scope := range []struct {
			actor, company uint
		}{
			{owner, companyID},
			{admin, companyID},
			{cleaner, 0},
		} {
			entries, err := repo.List(ctx, scope.actor, scope.company)

			if err != nil || len(entries) != 1 ||
				entries[0].Status != "accepted" {
				t.Fatalf("membership: %+v %v", entries, err)
			}
		}

		_, err = repo.Respond(ctx, cleaner, entry.ID, true)

		if !errors.Is(err, ErrTalentConflict) {
			t.Fatalf("duplicate acceptance: %v", err)
		}
	}) {
		return
	}

	t.Run("external_membership_consumes_no_seats", func(t *testing.T) {
		var count, external int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*),
                COUNT(*) FILTER (WHERE user_id=$2)
            FROM company_members
            WHERE company_id=$1
        `, companyID, cleaner).Scan(&count, &external)

		if err != nil || count != 3 || external != 0 {
			t.Fatalf("workspace count=%d external=%d err=%v",
				count, external, err)
		}
	})

	if !t.Run("cleaner_leaves_membership", func(t *testing.T) {
		_, err := repo.End(ctx, outsider, entry.ID, true)

		if !errors.Is(err, ErrTalentForbidden) {
			t.Fatalf("outsider removal: %v", err)
		}

		removed, err := repo.End(ctx, cleaner, entry.ID, true)

		if err != nil || removed == nil || removed.Status != "removed" {
			t.Fatalf("leave: %+v %v", removed, err)
		}
	}) {
		return
	}

	t.Run("admin_invitation_and_cleaner_decline", func(t *testing.T) {
		invited, err := repo.Invite(ctx, admin, companyID, cleaner, "Reinvite")

		if err != nil {
			t.Fatal(err)
		}

		declined, err := repo.Respond(ctx, cleaner, invited.ID, false)

		if err != nil || declined == nil || declined.Status != "declined" {
			t.Fatalf("decline: %+v %v", declined, err)
		}
	})

	t.Run("company_withdrawal", func(t *testing.T) {
		invited, err := repo.Invite(ctx, owner, companyID, cleaner, "New invite")

		if err != nil {
			t.Fatal(err)
		}

		withdrawn, err := repo.End(ctx, admin, invited.ID, false)

		if err != nil || withdrawn == nil || withdrawn.Status != "withdrawn" {
			t.Fatalf("withdrawal: %+v %v", withdrawn, err)
		}

		_, err = repo.Respond(ctx, cleaner, invited.ID, true)

		if !errors.Is(err, ErrTalentConflict) {
			t.Fatalf("withdrawn invitation accepted: %v", err)
		}
	})

	t.Run("company_removal", func(t *testing.T) {
		invited, err := repo.Invite(ctx, owner, companyID, cleaner, "New invite")

		if err != nil {
			t.Fatal(err)
		}

		if _, err = repo.Respond(ctx, cleaner, invited.ID, true); err != nil {
			t.Fatal(err)
		}

		removed, err := repo.End(ctx, owner, invited.ID, false)

		if err != nil || removed == nil || removed.Status != "removed" {
			t.Fatalf("removal: %+v %v", removed, err)
		}
	})

	t.Run("notification_and_history_integrity", func(t *testing.T) {
		var history, active, notifications int

		err := db.QueryRowContext(ctx, `
            SELECT COUNT(*),
                COUNT(*) FILTER (
                    WHERE status IN ('pending','accepted')
                )
            FROM company_talent_pool
            WHERE company_id=$1
        `, companyID).Scan(&history, &active)

		if err != nil || history != 4 || active != 0 {
			t.Fatalf("history=%d active=%d err=%v", history, active, err)
		}

		err = db.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM notifications
            WHERE user_id IN ($1,$2)
              AND type='talent_pool'
        `, owner, cleaner).Scan(&notifications)

		if err != nil || notifications != 10 {
			t.Fatalf("notifications=%d err=%v", notifications, err)
		}
	})

	commercialCleaners := make([]uint, 0, 52)

	for i := 0; i < 52; i++ {
		commercialCleaners = append(
			commercialCleaners,
			createUser("cleaner", "solo"),
		)
	}

	activeCount := func() int {
		t.Helper()
		var count int

		if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*)
            FROM company_talent_pool
            WHERE company_id=$1
              AND status IN ('pending','accepted')
        `, companyID).Scan(&count); err != nil {
			t.Fatal(err)
		}

		return count
	}

	if !t.Run("commercial_01_standard_capacity", func(t *testing.T) {
		for _, id := range commercialCleaners[:14] {
			if _, err := repo.Invite(
				ctx, owner, companyID, id, "Standard",
			); err != nil {
				t.Fatal(err)
			}
		}

		if activeCount() != 14 {
			t.Fatal("expected 14 active invitations")
		}

		results := make(chan error, 2)

		for _, id := range commercialCleaners[14:16] {
			go func(cleanerID uint) {
				_, err := repo.Invite(
					ctx, owner, companyID,
					cleanerID, "Concurrent",
				)
				results <- err
			}(id)
		}

		successes, denied := 0, 0

		for i := 0; i < 2; i++ {
			err := <-results
			switch {
			case err == nil:
				successes++
			case errors.Is(err, ErrTalentCapacity):
				denied++
			default:
				t.Fatal(err)
			}
		}

		if successes != 1 || denied != 1 || activeCount() != 15 {
			t.Fatalf("success=%d denied=%d count=%d",
				successes, denied, activeCount())
		}
	}) {
		return
	}

	t.Run("commercial_02_standard_bulk_denied", func(t *testing.T) {
		_, err := repo.InviteBulk(
			ctx, owner, companyID,
			commercialCleaners[16:18], "Bulk",
		)

		if !errors.Is(err, ErrTalentSubscription) {
			t.Fatalf("standard bulk: %v", err)
		}
	})

	if !t.Run("commercial_03_capacity_release", func(t *testing.T) {
		entries, err := repo.List(ctx, owner, companyID)
		if err != nil {
			t.Fatal(err)
		}

		released := false

		for _, e := range entries {
			if e.Status == "pending" {
				if _, err := repo.Respond(
					ctx, e.CleanerID, e.ID, false,
				); err != nil {
					t.Fatal(err)
				}

				released = true
				break
			}
		}

		if !released || activeCount() != 14 {
			t.Fatal("capacity not released")
		}

		if _, err := repo.Invite(
			ctx, owner, companyID,
			commercialCleaners[16], "Replacement",
		); err != nil {
			t.Fatal(err)
		}

		if activeCount() != 15 {
			t.Fatal("replacement capacity incorrect")
		}
	}) {
		return
	}

	if !t.Run("commercial_04_premium_bulk_capacity", func(t *testing.T) {
		setPlan(premiumPlan, false)

		entries, err := repo.InviteBulk(
			ctx, owner, companyID,
			commercialCleaners[17:52], "Premium bulk",
		)

		if err != nil || len(entries) != 35 || activeCount() != 50 {
			t.Fatalf("premium bulk count=%d active=%d err=%v",
				len(entries), activeCount(), err)
		}

		_, err = repo.Invite(
			ctx, owner, companyID,
			commercialCleaners[0], "Over capacity",
		)

		if !errors.Is(err, ErrTalentCapacity) {
			t.Fatalf("premium boundary: %v", err)
		}
	}) {
		return
	}

	t.Run("commercial_05_downgrade_preserves_relationships", func(t *testing.T) {
		setPlan(standardPlan, false)

		if activeCount() != 50 {
			t.Fatal("downgrade removed relationships")
		}

		_, err := repo.Invite(
			ctx, owner, companyID,
			commercialCleaners[0], "Downgraded",
		)

		if !errors.Is(err, ErrTalentCapacity) {
			t.Fatalf("downgrade capacity: %v", err)
		}
	})

	var acceptedEntry uint
	var acceptedCleaner uint

	if !t.Run("commercial_06_free_cleaner_acceptance", func(t *testing.T) {
		entries, err := repo.List(ctx, owner, companyID)
		if err != nil {
			t.Fatal(err)
		}

		for _, e := range entries {
			if e.Status != "pending" {
				continue
			}

			accepted, err := repo.Respond(
				ctx, e.CleanerID, e.ID, true,
			)

			if err != nil || accepted.Status != "accepted" {
				t.Fatalf("free cleaner acceptance: %v", err)
			}

			acceptedEntry = e.ID
			acceptedCleaner = e.CleanerID
			break
		}

		if acceptedEntry == 0 || activeCount() != 50 {
			t.Fatal("acceptance changed reserved capacity")
		}
	}) {
		return
	}

	t.Run("commercial_07_expired_subscription", func(t *testing.T) {
		setPlan(standardPlan, true)

		_, err := repo.Invite(
			ctx, owner, companyID,
			commercialCleaners[0], "Expired",
		)

		if !errors.Is(err, ErrTalentSubscription) {
			t.Fatalf("expired invitation: %v", err)
		}

		_, err = repo.End(ctx, owner, acceptedEntry, false)

		if !errors.Is(err, ErrTalentSubscription) {
			t.Fatalf("expired management: %v", err)
		}

		entries, err := repo.List(ctx, owner, companyID)

		if err != nil || len(entries) < 50 {
			t.Fatalf("history unavailable: %v", err)
		}
	})

	t.Run("commercial_08_cleaner_leave_after_expiry", func(t *testing.T) {
		_, err := repo.End(
			ctx, acceptedCleaner, acceptedEntry, true,
		)

		if err != nil || activeCount() != 49 {
			t.Fatalf("cleaner withdrawal: %v", err)
		}
	})

	t.Run("commercial_09_bulk_atomicity", func(t *testing.T) {
		setPlan(premiumPlan, false)

		entries, err := repo.List(ctx, owner, companyID)
		if err != nil {
			t.Fatal(err)
		}

		var duplicate uint

		for _, e := range entries {
			if e.Status == "pending" {
				duplicate = e.CleanerID
				break
			}
		}

		if duplicate == 0 {
			t.Fatal("duplicate fixture missing")
		}

		if _, err := repo.End(
			ctx, owner, acceptedEntry, false,
		); !errors.Is(err, ErrTalentConflict) {
			t.Fatalf("ended relationship: %v", err)
		}

		for _, e := range entries {
			if e.Status == "pending" && e.CleanerID != duplicate {
				if _, err := repo.End(
					ctx, owner, e.ID, false,
				); err != nil {
					t.Fatal(err)
				}
				break
			}
		}

		before := activeCount()

		_, err = repo.InviteBulk(
			ctx, owner, companyID,
			[]uint{acceptedCleaner, duplicate}, "Atomic",
		)

		if !errors.Is(err, ErrTalentConflict) {
			t.Fatalf("bulk duplicate: %v", err)
		}

		if activeCount() != before {
			t.Fatal("partial bulk invitation committed")
		}
	})

	t.Run("commercial_10_free_company_denied", func(t *testing.T) {
		if _, err := db.ExecContext(ctx, `
            DELETE FROM user_subscriptions
            WHERE user_id=$1
        `, owner); err != nil {
			t.Fatal(err)
		}

		_, err := repo.Invite(
			ctx, owner, companyID,
			acceptedCleaner, "Free company",
		)

		if !errors.Is(err, ErrTalentSubscription) {
			t.Fatalf("free company invitation: %v", err)
		}
	})
}
