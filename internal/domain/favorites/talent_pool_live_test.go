package favorites

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"

	"database/sql"
	"errors"
	"fmt"
	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"os"
	"regexp"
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

	if err != nil || !regexp.MustCompile(`^jobira_talent_test_[0-9]{14}$`).MatchString(name) ||
		port != 5433 || version != 78 || dirty {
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
			remove(`DELETE FROM user_subscriptions WHERE user_id=$1`, id)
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

		err := db.QueryRowContext(ctx, `
        SELECT id
        FROM subscription_plans
        WHERE plan_type='company'
          AND subscription_tier=$1
          AND billing_interval='annual' AND is_active=TRUE
    `, plan.tier).Scan(plan.id)

		if err != nil {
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

	var cleanerStandardPlan, cleanerPremiumPlan uint

	for _, plan := range []struct {
		tier string
		id   *uint
	}{
		{"standard", &cleanerStandardPlan},
		{"premium", &cleanerPremiumPlan},
	} {
		if err := db.QueryRowContext(ctx, `
        SELECT id FROM subscription_plans
        WHERE plan_type='solo'
          AND role_type='cleaner'
          AND subscription_tier=$1
          AND billing_interval='annual' AND is_active=TRUE
    `, plan.tier).Scan(plan.id); err != nil {
			t.Fatal(err)
		}
	}

	setCleanerPlan := func(t *testing.T, userID, planID uint, expired bool) {
		t.Helper()

		start := time.Now().UTC().Add(-48 * time.Hour)
		end := time.Now().UTC().Add(48 * time.Hour)

		if expired {
			end = time.Now().UTC().Add(-time.Hour)
		}

		if _, err := db.ExecContext(ctx, `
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
    `, userID, planID, start, end); err != nil {
			t.Fatal(err)
		}
	}

	repo := NewTalentPoolRepository(db)
	var entry *TalentPoolEntry

	if !t.Run("lifecycle_234_expiration_and_reminders", func(t *testing.T) {
		worker := NewTalentPoolEligibilityWorker(db)

		exec := func(query string, args ...interface{}) {
			t.Helper()
			if _, err := db.ExecContext(ctx, query, args...); err != nil {
				t.Fatal(err)
			}
		}

		statusOf := func(id uint) string {
			t.Helper()
			var status string
			if err := db.QueryRowContext(ctx, `
                SELECT status FROM company_talent_pool WHERE id=$1
            `, id).Scan(&status); err != nil {
				t.Fatal(err)
			}
			return status
		}

		notificationCount := func(pattern string) int {
			t.Helper()
			var count int
			if err := db.QueryRowContext(ctx, `
                SELECT COUNT(*) FROM notifications
                WHERE dedupe_key LIKE $1
            `, pattern).Scan(&count); err != nil {
				t.Fatal(err)
			}
			return count
		}

		makeInvitation := func(hours int) (uint, uint) {
			t.Helper()

			recipient := createUser("cleaner", "solo")

			id := insert(`
                INSERT INTO company_talent_pool (
                    company_id, cleaner_id, invited_by,
                    created_at, expires_at
                )
                VALUES (
                    $1,$2,$3,
                    NOW() + ($4::int * INTERVAL '1 hour') - INTERVAL '720 hours',
                    NOW() + ($4::int * INTERVAL '1 hour')
                )
                RETURNING id
            `, companyID, recipient, owner, hours)

			return id, recipient
		}

		if !t.Run("02_exact_30_day_validity", func(t *testing.T) {
			recipient := createUser("cleaner", "solo")

			id := insert(`
                INSERT INTO company_talent_pool (
                    company_id,cleaner_id,invited_by
                )
                VALUES ($1,$2,$3)
                RETURNING id
            `, companyID, recipient, owner)

			var valid bool
			if err := db.QueryRowContext(ctx, `
                SELECT expires_at-created_at=INTERVAL '720 hours'
                FROM company_talent_pool WHERE id=$1
            `, id).Scan(&valid); err != nil || !valid {
				t.Fatalf("invalid invitation duration: %v", err)
			}
		}) {
			return
		}

		expiredID, expiredCleaner := makeInvitation(-1)

		setCleanerPlan(t, expiredCleaner, cleanerStandardPlan, false)

		if !t.Run("03_expired_acceptance_rejected", func(t *testing.T) {
			_, err := repo.Respond(ctx, expiredCleaner, expiredID, true)

			if !errors.Is(err, ErrTalentConflict) {
				t.Fatalf("expected expired invitation conflict: %v", err)
			}

			if statusOf(expiredID) != "pending" {
				t.Fatal("expired acceptance mutated invitation")
			}
		}) {
			return
		}

		if !t.Run("04_expired_withdrawal_rejected", func(t *testing.T) {
			_, err := repo.End(ctx, owner, expiredID, false)

			if !errors.Is(err, ErrTalentConflict) {
				t.Fatalf("expected expired withdrawal conflict: %v", err)
			}

			if statusOf(expiredID) != "pending" {
				t.Fatal("expired withdrawal mutated invitation")
			}
		}) {
			return
		}

		if !t.Run("05_background_expiration", func(t *testing.T) {
			processed, err := worker.ProcessExpiredInvitation(ctx)

			if err != nil || !processed {
				t.Fatalf("expiration failed: %v %v", processed, err)
			}

			if statusOf(expiredID) != "expired" {
				t.Fatal("invitation was not expired")
			}

			var valid bool

			if err := db.QueryRowContext(ctx, `
                SELECT ended_at >= expires_at
                    AND responded_at IS NULL
                    AND ended_by IS NULL
                FROM company_talent_pool WHERE id=$1
            `, expiredID).Scan(&valid); err != nil || !valid {
				t.Fatalf("invalid expiration history: %v", err)
			}
		}) {
			return
		}

		if !t.Run("06_expiration_deduplication", func(t *testing.T) {
			key := fmt.Sprintf("talent-pool-expired:%d:%%", expiredID)

			if notificationCount(key) != 2 {
				t.Fatal("expected two expiration notifications")
			}

			processed, err := worker.ProcessExpiredInvitation(ctx)

			if err != nil || processed {
				t.Fatalf("unexpected duplicate expiration: %v %v", processed, err)
			}

			if notificationCount(key) != 2 {
				t.Fatal("duplicate expiration notifications")
			}
		}) {
			return
		}

		if !t.Run("07_reinvitation_capacity_release", func(t *testing.T) {
			id, recipient := makeInvitation(-2)

			invited, err := repo.Invite(
				ctx, owner, companyID, recipient,
				"Lifecycle reinvitation fixture",
			)

			if err != nil {
				t.Fatal(err)
			}

			if invited.ID == id || statusOf(id) != "expired" {
				t.Fatal("expired invitation was not replaced safely")
			}

			if statusOf(invited.ID) != "pending" {
				t.Fatal("replacement invitation not pending")
			}

			var count int

			if err := db.QueryRowContext(ctx, `
                SELECT COUNT(*) FROM company_talent_pool
                WHERE company_id=$1 AND cleaner_id=$2
                  AND status IN ('pending','accepted')
            `, companyID, recipient).Scan(&count); err != nil || count != 1 {
				t.Fatalf("incorrect active capacity: %d %v", count, err)
			}
		}) {
			return
		}

		reminderID, _ := makeInvitation(144)

		if !t.Run("08_seven_day_reminder", func(t *testing.T) {
			processed, err := worker.ProcessInvitationReminder(ctx)

			if err != nil || !processed {
				t.Fatalf("seven-day reminder failed: %v %v", processed, err)
			}

			var valid bool

			if err := db.QueryRowContext(ctx, `
                SELECT seven_day_reminder_at IS NOT NULL
                    AND one_day_reminder_at IS NULL
                FROM company_talent_pool WHERE id=$1
            `, reminderID).Scan(&valid); err != nil || !valid {
				t.Fatalf("invalid seven-day reminder state: %v", err)
			}

			key := fmt.Sprintf("talent-pool-reminder:%d:7:%%", reminderID)

			if notificationCount(key) != 2 {
				t.Fatal("seven-day notification count incorrect")
			}
		}) {
			return
		}

		if !t.Run("09_one_day_reminder", func(t *testing.T) {
			// Advance the fixture clock while preserving the
			// original seven-day reminder history.
			exec(`
                UPDATE company_talent_pool
                SET expires_at=expires_at-INTERVAL '132 hours',
                    created_at=created_at-INTERVAL '132 hours',
                    seven_day_reminder_at=seven_day_reminder_at-INTERVAL '132 hours'
                WHERE id=$1
            `, reminderID)

			processed, err := worker.ProcessInvitationReminder(ctx)

			if err != nil || !processed {
				t.Fatalf("one-day reminder failed: %v %v", processed, err)
			}

			var valid bool

			if err := db.QueryRowContext(ctx, `
                SELECT seven_day_reminder_at IS NOT NULL
                    AND one_day_reminder_at IS NOT NULL
                FROM company_talent_pool WHERE id=$1
            `, reminderID).Scan(&valid); err != nil || !valid {
				t.Fatalf("invalid one-day reminder state: %v", err)
			}
		}) {
			return
		}

		if !t.Run("10_reminder_deduplication", func(t *testing.T) {
			processed, err := worker.ProcessInvitationReminder(ctx)

			if err != nil || processed {
				t.Fatalf("duplicate reminder processing: %v %v", processed, err)
			}

			for _, days := range []int{7, 1} {
				key := fmt.Sprintf(
					"talent-pool-reminder:%d:%d:%%",
					reminderID, days,
				)

				if notificationCount(key) != 2 {
					t.Fatalf("incorrect reminder count for %d days", days)
				}
			}
		}) {
			return
		}

		if !t.Run("11_notification_failure_recovery", func(t *testing.T) {
			failedID, _ := makeInvitation(-3)
			healthyID, _ := makeInvitation(-2)

			functionName := fmt.Sprintf("talent_234_fail_%d", failedID)
			triggerName := functionName

			exec(fmt.Sprintf(`
                CREATE FUNCTION %s() RETURNS trigger
                LANGUAGE plpgsql AS $body$
                BEGIN
                    IF NEW.dedupe_key = 'talent-pool-expired:%d:%d' THEN
                        RAISE EXCEPTION 'injected notification failure';
                    END IF;
                    RETURN NEW;
                END;
                $body$
            `, functionName, failedID, owner))

			defer func() {
				exec(fmt.Sprintf("DROP FUNCTION IF EXISTS %s() CASCADE", functionName))
			}()

			exec(fmt.Sprintf(`
                CREATE TRIGGER %s
                BEFORE INSERT ON notifications
                FOR EACH ROW EXECUTE FUNCTION %s()
            `, triggerName, functionName))

			var selected uint

			processed, err := worker.processExpiredInvitation(
				ctx, nil, &selected,
			)

			if err == nil || processed || selected != failedID {
				t.Fatalf("expected injected failure: %d %v %v", selected, processed, err)
			}

			if statusOf(failedID) != "pending" {
				t.Fatal("failed expiration did not roll back")
			}

			key := fmt.Sprintf("talent-pool-expired:%d:%%", failedID)

			if notificationCount(key) != 0 {
				t.Fatal("partial notification transaction committed")
			}

			processed, err = worker.processExpiredInvitation(
				ctx, []int64{int64(failedID)}, &selected,
			)

			if err != nil || !processed || selected != healthyID {
				t.Fatalf("healthy invitation blocked: %d %v", selected, err)
			}

			exec(fmt.Sprintf(
				"DROP TRIGGER %s ON notifications",
				triggerName,
			))

			processed, err = worker.ProcessExpiredInvitation(ctx)

			if err != nil || !processed || statusOf(failedID) != "expired" {
				t.Fatalf("expiration recovery failed: %v", err)
			}

			if notificationCount(key) != 2 {
				t.Fatal("recovered notification count incorrect")
			}
		}) {
			return
		}

		if !t.Run("12_accepted_relationship_protection", func(t *testing.T) {
			id, _ := makeInvitation(-1)

			exec(`
                UPDATE company_talent_pool
                SET status='accepted',
                    responded_at=expires_at-INTERVAL '1 hour'
                WHERE id=$1
            `, id)

			processed, err := worker.ProcessExpiredInvitation(ctx)

			if err != nil || processed {
				t.Fatalf("accepted relationship selected: %v %v", processed, err)
			}

			if statusOf(id) != "accepted" {
				t.Fatal("accepted relationship was expired")
			}
		}) {
			return
		}

		if !t.Run("13_actual_scheduler_execution", func(t *testing.T) {
			expired, _ := makeInvitation(-1)
			reminder, _ := makeInvitation(12)

			runCtx, cancel := context.WithCancel(ctx)
			done := make(chan error, 1)

			go func() {
				done <- worker.Run(runCtx)
			}()

			defer func() {
				cancel()
				select {
				case err := <-done:
					if err != nil {
						t.Errorf("worker shutdown failed: %v", err)
					}
				case <-time.After(10 * time.Second):
					t.Error("worker did not shut down")
				}
			}()

			deadline := time.Now().Add(20 * time.Second)

			for {
				var reminded bool

				err := db.QueryRowContext(ctx, `
                    SELECT one_day_reminder_at IS NOT NULL
                    FROM company_talent_pool
                    WHERE id=$1
                `, reminder).Scan(&reminded)

				if err != nil {
					t.Fatal(err)
				}

				if statusOf(expired) == "expired" && reminded {
					break
				}

				if time.Now().After(deadline) {
					t.Fatal("scheduler did not process lifecycle")
				}

				time.Sleep(200 * time.Millisecond)
			}

			if notificationCount(fmt.Sprintf(
				"talent-pool-expired:%d:%%", expired,
			)) != 2 {
				t.Fatal("scheduler expiration notifications incorrect")
			}

			if notificationCount(fmt.Sprintf(
				"talent-pool-reminder:%d:1:%%", reminder,
			)) != 2 {
				t.Fatal("scheduler reminder notifications incorrect")
			}
		}) {
			return
		}

		if !t.Run("14_full_capacity_replacement", func(t *testing.T) {
			exec(`
                DELETE FROM company_talent_pool
                WHERE company_id=$1
            `, companyID)

			setPlan(standardPlan, false)

			for i := 0; i < 14; i++ {
				makeInvitation(720)
			}

			expired, recipient := makeInvitation(-1)

			var before int

			if err := db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM company_talent_pool
                WHERE company_id=$1
                  AND status IN ('pending','accepted')
            `, companyID).Scan(&before); err != nil || before != 15 {
				t.Fatalf("invalid capacity fixture: %d %v", before, err)
			}

			replacement, err := repo.Invite(
				ctx, owner, companyID, recipient,
				"Full capacity replacement",
			)

			if err != nil {
				t.Fatal(err)
			}

			if replacement.ID == expired || statusOf(expired) != "expired" {
				t.Fatal("expired invitation was not replaced")
			}

			var occupied int

			if err := db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM company_talent_pool
                WHERE company_id=$1
                  AND status IN ('pending','accepted')
            `, companyID).Scan(&occupied); err != nil || occupied != 15 {
				t.Fatalf("incorrect final capacity: %d %v", occupied, err)
			}

			extra := createUser("cleaner", "solo")

			_, err = repo.Invite(
				ctx, owner, companyID, extra,
				"Capacity overflow fixture",
			)

			if err == nil {
				t.Fatal("capacity overflow was allowed")
			}
		}) {
			return
		}

		if !t.Run("15_offer_entitlement_authorization", func(t *testing.T) {
			exec(`
                DELETE FROM company_talent_pool
                WHERE company_id=$1
            `, companyID)

			setPlan(standardPlan, false)

			relationshipID, recipient := makeInvitation(720)

			setCleanerPlan(
				t, recipient, cleanerStandardPlan, false,
			)

			authorize := func(actor uint) error {
				tx, err := db.BeginTx(ctx, nil)
				if err != nil {
					return err
				}
				defer tx.Rollback()

				err = AuthorizeTalentPoolOfferInTransaction(
					ctx, tx, actor, companyID, recipient,
				)
				if err != nil {
					return err
				}

				return tx.Commit()
			}

			assertAllowed := func(t *testing.T, actor uint) {
				t.Helper()

				if err := authorize(actor); err != nil {
					t.Fatalf("authorization rejected: %v", err)
				}
			}

			assertDenied := func(
				t *testing.T,
				actor uint,
				expected error,
			) {
				t.Helper()

				if err := authorize(actor); !errors.Is(err, expected) {
					t.Fatalf("expected %v, received %v", expected, err)
				}
			}

			if !t.Run("pending_relationship_denied", func(t *testing.T) {
				assertDenied(t, owner, ErrTalentForbidden)
			}) {
				return
			}

			exec(`
                UPDATE company_talent_pool
                SET status='accepted',
                    responded_at=NOW(),
                    updated_at=NOW()
                WHERE id=$1
            `, relationshipID)

			if !t.Run("eligible_owner_authorized", func(t *testing.T) {
				assertAllowed(t, owner)
			}) {
				return
			}

			if !t.Run("eligible_admin_authorized", func(t *testing.T) {
				assertAllowed(t, admin)
			}) {
				return
			}

			if !t.Run("outsider_denied", func(t *testing.T) {
				assertDenied(t, outsider, ErrTalentForbidden)
			}) {
				return
			}

			if !t.Run("free_cleaner_denied", func(t *testing.T) {
				exec(`
                    DELETE FROM user_subscriptions
                    WHERE user_id=$1
                `, recipient)

				assertDenied(
					t, owner, ErrCleanerTalentSubscription,
				)

				if statusOf(relationshipID) != "accepted" {
					t.Fatal("relationship was not preserved")
				}
			}) {
				return
			}

			if !t.Run("cleaner_subscription_restored", func(t *testing.T) {
				setCleanerPlan(
					t, recipient, cleanerStandardPlan, false,
				)

				assertAllowed(t, owner)

				if statusOf(relationshipID) != "accepted" {
					t.Fatal("restoration changed relationship")
				}
			}) {
				return
			}

			if !t.Run("expired_company_denied", func(t *testing.T) {
				setPlan(standardPlan, true)

				assertDenied(t, owner, ErrTalentSubscription)

				if statusOf(relationshipID) != "accepted" {
					t.Fatal("company expiry removed relationship")
				}
			}) {
				return
			}

			if !t.Run("company_subscription_restored", func(t *testing.T) {
				setPlan(standardPlan, false)

				assertAllowed(t, owner)
			}) {
				return
			}

			if !t.Run("suspended_cleaner_denied", func(t *testing.T) {
				exec(`
                    UPDATE users
                    SET account_status='suspended'
                    WHERE id=$1
                `, recipient)

				defer exec(`
                    UPDATE users
                    SET account_status='active'
                    WHERE id=$1
                `, recipient)

				assertDenied(t, owner, ErrTalentForbidden)
			}) {
				return
			}

			if !t.Run("removed_relationship_denied", func(t *testing.T) {
				exec(`
                    UPDATE company_talent_pool
                    SET status='removed',
                        ended_at=NOW(),
                        ended_by=$2,
                        updated_at=NOW()
                    WHERE id=$1
                `, relationshipID, owner)

				assertDenied(t, owner, ErrTalentForbidden)
			}) {
				return
			}
		}) {
			return
		}

		// Restore the original fixture's empty Talent Pool state.
		exec(`DELETE FROM company_talent_pool WHERE company_id=$1`, companyID)

		for _, id := range users {
			exec(`DELETE FROM notifications WHERE user_id=$1`, id)
		}

	}) {
		return
	}

	if !t.Run("discovery_authorization_and_filtering", func(t *testing.T) {
		contains := func(items []TalentPoolCandidate, id uint) bool {
			for _, item := range items {
				if item.CleanerID == id {
					return true
				}
			}
			return false
		}

		checkEligibility := func(expected bool) {
			t.Helper()

			items, err := repo.Discover(ctx, owner, companyID, "")
			if err != nil {
				t.Fatal(err)
			}

			for _, item := range items {
				if item.CleanerID == cleaner {
					if item.SubscriptionEligible != expected {
						t.Fatalf("eligibility=%v expected=%v",
							item.SubscriptionEligible, expected)
					}
					return
				}
			}

			t.Fatal("External cleaner missing from discovery")
		}

		// 1. Owner can discover free external cleaners.
		checkEligibility(false)

		// 2. Active administrator can discover cleaners.
		items, err := repo.Discover(ctx, admin, companyID, "")
		if err != nil || !contains(items, cleaner) {
			t.Fatalf("admin discovery: %+v %v", items, err)
		}

		// 3. Unauthorized actors cannot discover cleaners.
		for _, actor := range []uint{outsider, member} {
			if _, err := repo.Discover(
				ctx, actor, companyID, "",
			); !errors.Is(err, ErrTalentForbidden) {
				t.Fatalf("unauthorized discovery: %v", err)
			}
		}

		// 4. Internal workspace members are excluded.
		if contains(items, member) || contains(items, admin) {
			t.Fatal("Internal member exposed in discovery")
		}

		// 5. Search filtering.
		items, err = repo.Discover(
			ctx, owner, companyID,
			"no-matching-talent-fixture-983721",
		)
		if err != nil || len(items) != 0 {
			t.Fatalf("search filtering: %+v %v", items, err)
		}

		// 6. Paid eligibility is reflected immediately.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, false)
		checkEligibility(true)

		// 7. Expired cleaner remains discoverable but ineligible.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, true)
		checkEligibility(false)

		if _, err := db.ExecContext(ctx, `
        DELETE FROM user_subscriptions WHERE user_id=$1
    `, cleaner); err != nil {
			t.Fatal(err)
		}

		// 8. Blocked cleaner is excluded.
		if _, err := db.ExecContext(ctx, `
        INSERT INTO blocked_cleaners (client_id, cleaner_id, created_at)
        VALUES ($1,$2,NOW())
    `, owner, cleaner); err != nil {
			t.Fatal(err)
		}

		items, err = repo.Discover(ctx, owner, companyID, "")
		if err != nil || contains(items, cleaner) {
			t.Fatalf("blocked cleaner discovery: %+v %v", items, err)
		}

		if _, err := db.ExecContext(ctx, `
        DELETE FROM blocked_cleaners
        WHERE client_id=$1 AND cleaner_id=$2
    `, owner, cleaner); err != nil {
			t.Fatal(err)
		}

		// 9. Expired company cannot use discovery.
		setPlan(standardPlan, true)

		if _, err := repo.Discover(
			ctx, owner, companyID, "",
		); !errors.Is(err, ErrTalentSubscription) {
			t.Fatalf("expired company discovery: %v", err)
		}

		setPlan(standardPlan, false)

		// 10. Invalid identifiers are rejected.
		if _, err := repo.Discover(
			ctx, 0, companyID, "",
		); !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("invalid actor: %v", err)
		}
	}) {
		return
	}

	if !t.Run("discovery_suspended_account_security", func(t *testing.T) {
		setStatus := func(id uint, status string) {
			t.Helper()

			if _, err := db.ExecContext(ctx, `
            UPDATE users
            SET account_status=$2
            WHERE id=$1
        `, id, status); err != nil {
				t.Fatal(err)
			}
		}

		contains := func(items []TalentPoolCandidate, id uint) bool {
			for _, item := range items {
				if item.CleanerID == id {
					return true
				}
			}
			return false
		}

		// 1. Active external cleaner is discoverable.
		items, err := repo.Discover(ctx, owner, companyID, "")
		if err != nil || !contains(items, cleaner) {
			t.Fatalf("active cleaner missing: %v", err)
		}

		// 2. Suspended cleaner is excluded.
		setStatus(cleaner, "suspended")

		items, err = repo.Discover(ctx, owner, companyID, "")
		if err != nil || contains(items, cleaner) {
			t.Fatalf("suspended cleaner exposed: %v", err)
		}

		// 3. Restored cleaner becomes discoverable again.
		setStatus(cleaner, "active")

		items, err = repo.Discover(ctx, owner, companyID, "")
		if err != nil || !contains(items, cleaner) {
			t.Fatalf("restored cleaner missing: %v", err)
		}

		// 4. Suspended administrator cannot discover cleaners.
		setStatus(admin, "suspended")

		if _, err := repo.Discover(
			ctx, admin, companyID, "",
		); !errors.Is(err, ErrTalentForbidden) {
			t.Fatalf("suspended administrator: %v", err)
		}

		setStatus(admin, "active")

		// 5. Suspended owner cannot discover cleaners.
		setStatus(owner, "suspended")

		if _, err := repo.Discover(
			ctx, owner, companyID, "",
		); !errors.Is(err, ErrTalentForbidden) {
			t.Fatalf("suspended owner: %v", err)
		}

		// 6. Administrator cannot bypass suspended owner.
		if _, err := repo.Discover(
			ctx, admin, companyID, "",
		); !errors.Is(err, ErrTalentForbidden) {
			t.Fatalf("suspended owner bypass: %v", err)
		}

		setStatus(owner, "active")
	}) {
		return
	}

	if !t.Run("discovery_http_authorization", func(t *testing.T) {
		router := chi.NewRouter()

		RegisterTalentPoolRoutes(
			router,
			NewTalentPoolHandler(repo),
			func(next http.Handler) http.Handler {
				return next
			},
		)

		endpoint := fmt.Sprintf(
			"/talent-pool/companies/%d/discovery",
			companyID,
		)

		request := func(actor uint, path string) *httptest.ResponseRecorder {
			t.Helper()

			req := httptest.NewRequest(http.MethodGet, path, nil)

			if actor != 0 {
				role := "cleaner"
				if actor == owner {
					role = "company"
				}

				req = req.WithContext(identity.WithUser(
					req.Context(),
					identity.UserIdentity{
						UserID: actor,
						Role:   role,
					},
				))
			}

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, req)

			return recorder
		}

		checkStatus := func(actor uint, path string, expected int) {
			t.Helper()

			recorder := request(actor, path)

			if recorder.Code != expected {
				t.Fatalf(
					"actor=%d status=%d expected=%d body=%s",
					actor, recorder.Code, expected,
					recorder.Body.String(),
				)
			}
		}

		// 1. Missing authenticated identity.
		checkStatus(0, endpoint, http.StatusUnauthorized)

		// 2. Outsider cannot access company discovery.
		checkStatus(outsider, endpoint, http.StatusForbidden)

		// 3. Internal cleaner cannot access discovery.
		checkStatus(member, endpoint, http.StatusForbidden)

		// 4. Owner receives a successful response.
		recorder := request(owner, endpoint)

		if recorder.Code != http.StatusOK {
			t.Fatalf("owner discovery: %d %s",
				recorder.Code, recorder.Body.String())
		}

		// 5. Sensitive discovery response cannot be cached.
		if recorder.Header().Get("Cache-Control") != "no-store" {
			t.Fatal("Discovery cache protection missing")
		}

		// 6. Response contains the expected external cleaner.
		var candidates []TalentPoolCandidate

		if err := json.Unmarshal(
			recorder.Body.Bytes(), &candidates,
		); err != nil {
			t.Fatal(err)
		}

		found := false

		for _, candidate := range candidates {
			if candidate.CleanerID == cleaner {
				found = true
			}

			if candidate.CleanerID == member ||
				candidate.CleanerID == admin {
				t.Fatal("Internal member exposed through HTTP")
			}
		}

		if !found {
			t.Fatal("External cleaner missing from HTTP response")
		}

		// 7. Active administrator receives access.
		checkStatus(admin, endpoint, http.StatusOK)

		// 8. Invalid company identifier.
		checkStatus(
			owner,
			"/talent-pool/companies/invalid/discovery",
			http.StatusBadRequest,
		)

		// 9. Zero company identifier.
		checkStatus(
			owner,
			"/talent-pool/companies/0/discovery",
			http.StatusBadRequest,
		)

		// 10. Oversized search input.
		checkStatus(
			owner,
			endpoint+"?search="+strings.Repeat("a", 101),
			http.StatusBadRequest,
		)

		// 11. Expired company access.
		setPlan(standardPlan, true)

		checkStatus(owner, endpoint, http.StatusForbidden)
		checkStatus(admin, endpoint, http.StatusForbidden)

		setPlan(standardPlan, false)
	}) {
		return
	}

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

	t.Run("discovery_excludes_pending_invitation", func(t *testing.T) {
		items, err := repo.Discover(ctx, owner, companyID, "")
		if err != nil {
			t.Fatal(err)
		}

		for _, item := range items {
			if item.CleanerID == cleaner {
				t.Fatal("Pending invitation exposed in discovery")
			}
		}
	})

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

	if !t.Run("automatic_eligibility_notifications", func(t *testing.T) {
		worker := NewTalentPoolEligibilityWorker(db)

		markDue := func() {
			t.Helper()

			if _, err := db.ExecContext(ctx, `
                UPDATE company_talent_pool
                SET eligibility_checked_at=NULL
                WHERE id=$1
            `, entry.ID); err != nil {
				t.Fatal(err)
			}
		}

		check := func(eligible bool, revision int64, count int) {
			t.Helper()

			var actual sql.NullBool
			var actualRevision int64
			var status string

			if err := db.QueryRowContext(ctx, `
                SELECT last_subscription_eligible,
                       eligibility_revision,status
                FROM company_talent_pool
                WHERE id=$1
            `, entry.ID).Scan(
				&actual, &actualRevision, &status,
			); err != nil {
				t.Fatal(err)
			}

			if !actual.Valid ||
				actual.Bool != eligible ||
				actualRevision != revision ||
				status != "pending" {
				t.Fatalf(
					"eligibility=%+v revision=%d status=%s",
					actual, actualRevision, status,
				)
			}

			var notifications int

			if err := db.QueryRowContext(ctx, `
                SELECT COUNT(*)
                FROM notifications
                WHERE dedupe_key LIKE $1
            `, fmt.Sprintf(
				"talent-pool-eligibility:%d:%%",
				entry.ID,
			)).Scan(&notifications); err != nil {
				t.Fatal(err)
			}

			if notifications != count {
				t.Fatalf(
					"notifications=%d expected=%d",
					notifications, count,
				)
			}
		}

		process := func() {
			t.Helper()

			markDue()

			processed, err := worker.ProcessOne(ctx)
			if err != nil || !processed {
				t.Fatalf("processed=%v err=%v", processed, err)
			}
		}

		// 1. Initial free eligibility recorded at invitation.
		check(false, 0, 0)

		// 2. Unchanged eligibility generates no notification.
		process()
		check(false, 0, 0)

		// 3. Activation unlocks the pending invitation.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, false)
		process()
		check(true, 1, 2)

		// 4. Repeated scan is idempotent.
		process()
		check(true, 1, 2)

		// 5. Expiry preserves the invitation.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, true)
		process()
		check(false, 2, 4)

		// 6. Concurrent processing cannot duplicate a transition.
		setCleanerPlan(t, cleaner, cleanerPremiumPlan, false)
		markDue()

		results := make(chan error, 2)

		for i := 0; i < 2; i++ {
			go func() {
				_, err := worker.ProcessOne(ctx)
				results <- err
			}()
		}

		for i := 0; i < 2; i++ {
			if err := <-results; err != nil {
				t.Fatal(err)
			}
		}

		check(true, 3, 6)

		// 7. Expiry after restoration is a distinct transition.
		setCleanerPlan(t, cleaner, cleanerPremiumPlan, true)
		process()
		check(false, 4, 8)

		// Restore the original fixture conditions.
		if _, err := db.ExecContext(ctx, `
            DELETE FROM notifications
            WHERE dedupe_key LIKE $1
        `, fmt.Sprintf(
			"talent-pool-eligibility:%d:%%",
			entry.ID,
		)); err != nil {
			t.Fatal(err)
		}

		if _, err := db.ExecContext(ctx, `
            DELETE FROM user_subscriptions
            WHERE user_id=$1
        `, cleaner); err != nil {
			t.Fatal(err)
		}
	}) {
		return
	}

	if !t.Run("acceptance_and_mutual_membership", func(t *testing.T) {
		if entry.CleanerSubscriptionEligible || !entry.SubscriptionRequired {
			t.Fatalf("free invitation eligibility: %+v", entry)
		}

		if _, err := repo.Respond(ctx, cleaner, entry.ID, true); !errors.Is(err, ErrCleanerTalentSubscription) {
			t.Fatalf("free acceptance should be denied: %v", err)
		}

		setCleanerPlan(t, cleaner, cleanerStandardPlan, false)

		entries, err := repo.List(ctx, cleaner, 0)
		if err != nil || len(entries) != 1 ||
			!entries[0].CleanerSubscriptionEligible ||
			entries[0].SubscriptionRequired ||
			entries[0].Status != "pending" {
			t.Fatalf("subscription unlock: %+v %v", entries, err)
		}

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

	if !t.Run("accepted_membership_eligibility_transitions", func(t *testing.T) {
		worker := NewTalentPoolEligibilityWorker(db)

		prefix := fmt.Sprintf(
			"talent-pool-eligibility:%d:%%", entry.ID,
		)

		var baseline int64
		var initial sql.NullBool

		if err := db.QueryRowContext(ctx, `
        SELECT last_subscription_eligible,
               eligibility_revision
        FROM company_talent_pool
        WHERE id=$1
    `, entry.ID).Scan(&initial, &baseline); err != nil {
			t.Fatal(err)
		}

		if !initial.Valid || !initial.Bool {
			t.Fatal("Acceptance failed to synchronize eligibility baseline")
		}

		process := func() {
			t.Helper()

			if _, err := db.ExecContext(ctx, `
            UPDATE company_talent_pool
            SET eligibility_checked_at=NULL
            WHERE id=$1
        `, entry.ID); err != nil {
				t.Fatal(err)
			}

			processed, err := worker.ProcessOne(ctx)
			if err != nil || !processed {
				t.Fatalf("processed=%v err=%v", processed, err)
			}
		}

		check := func(expected bool, revision int64, notifications int) {
			t.Helper()

			var eligible sql.NullBool
			var actualRevision int64
			var status string
			var count int

			if err := db.QueryRowContext(ctx, `
            SELECT last_subscription_eligible,
                   eligibility_revision,status
            FROM company_talent_pool
            WHERE id=$1
        `, entry.ID).Scan(
				&eligible, &actualRevision, &status,
			); err != nil {
				t.Fatal(err)
			}

			if !eligible.Valid ||
				eligible.Bool != expected ||
				actualRevision != revision ||
				status != "accepted" {
				t.Fatalf("eligible=%+v revision=%d status=%s",
					eligible, actualRevision, status)
			}

			if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM notifications
            WHERE dedupe_key LIKE $1
        `, prefix).Scan(&count); err != nil {
				t.Fatal(err)
			}

			if count != notifications {
				t.Fatalf("notifications=%d expected=%d",
					count, notifications)
			}
		}

		// 1. Accepted membership baseline.
		check(true, baseline, 0)

		// 2. Accepted cleaner is excluded from discovery.
		candidates, err := repo.Discover(ctx, owner, companyID, "")
		if err != nil {
			t.Fatal(err)
		}

		for _, candidate := range candidates {
			if candidate.CleanerID == cleaner {
				t.Fatal("Accepted cleaner exposed in discovery")
			}
		}

		// 3. Subscription expiry preserves accepted membership.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, true)
		process()
		check(false, baseline+1, 2)

		// 4. Repeated expiry processing is idempotent.
		process()
		check(false, baseline+1, 2)

		// 5. Restoration preserves the original relationship.
		setCleanerPlan(t, cleaner, cleanerPremiumPlan, false)
		process()
		check(true, baseline+2, 4)

		// 6. Repeated restoration processing is idempotent.
		process()
		check(true, baseline+2, 4)

		// 7. Restore the original fixture subscription.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, false)

		if _, err := db.ExecContext(ctx, `
        DELETE FROM notifications
        WHERE dedupe_key LIKE $1
    `, prefix); err != nil {
			t.Fatal(err)
		}
	}) {
		return
	}

	if !t.Run("eligibility_worker_failure_recovery", func(t *testing.T) {
		worker := NewTalentPoolEligibilityWorker(db)

		prefix := fmt.Sprintf(
			"talent-pool-eligibility:%d:%%", entry.ID,
		)

		var baseline int64

		if err := db.QueryRowContext(ctx, `
        SELECT eligibility_revision
        FROM company_talent_pool
        WHERE id=$1
    `, entry.ID).Scan(&baseline); err != nil {
			t.Fatal(err)
		}

		exec := func(query string, args ...interface{}) {
			t.Helper()
			if _, err := db.ExecContext(ctx, query, args...); err != nil {
				t.Fatal(err)
			}
		}

		cleanup := func() {
			if _, err := db.ExecContext(ctx, `
            DROP TRIGGER IF EXISTS
                talent_fixture_notification_failure
            ON notifications
        `); err != nil {
				t.Error(err)
			}

			if _, err := db.ExecContext(ctx, `
            DROP FUNCTION IF EXISTS
                talent_fixture_notification_failure()
        `); err != nil {
				t.Error(err)
			}
		}

		defer cleanup()

		// 1. Inject a targeted notification failure.
		exec(fmt.Sprintf(`
        CREATE FUNCTION talent_fixture_notification_failure()
        RETURNS trigger
        LANGUAGE plpgsql
        AS $fixture$
        BEGIN
            IF NEW.dedupe_key LIKE
                'talent-pool-eligibility:%d:%%'
            THEN
                RAISE EXCEPTION 'Injected eligibility notification failure';
            END IF;

            RETURN NEW;
        END;
        $fixture$
    `, entry.ID))

		exec(`
        CREATE TRIGGER talent_fixture_notification_failure
        BEFORE INSERT ON notifications
        FOR EACH ROW
        EXECUTE FUNCTION talent_fixture_notification_failure()
    `)

		setCleanerPlan(t, cleaner, cleanerStandardPlan, true)

		exec(`
        UPDATE company_talent_pool
        SET eligibility_checked_at=NULL
        WHERE id=$1
    `, entry.ID)

		// 2. Failed processing must identify the affected entry.
		var selectedID uint

		processed, err := worker.processOne(
			ctx, nil, &selectedID,
		)

		if err == nil || processed || selectedID != entry.ID {
			t.Fatalf(
				"expected failure: processed=%v selected=%d err=%v",
				processed, selectedID, err,
			)
		}

		check := func(expected bool, revision int64, notifications int) {
			t.Helper()

			var eligible sql.NullBool
			var actualRevision int64
			var status string
			var count int

			if err := db.QueryRowContext(ctx, `
            SELECT last_subscription_eligible,
                   eligibility_revision,status
            FROM company_talent_pool
            WHERE id=$1
        `, entry.ID).Scan(
				&eligible, &actualRevision, &status,
			); err != nil {
				t.Fatal(err)
			}

			if !eligible.Valid ||
				eligible.Bool != expected ||
				actualRevision != revision ||
				status != "accepted" {
				t.Fatalf(
					"eligible=%+v revision=%d status=%s",
					eligible, actualRevision, status,
				)
			}

			if err := db.QueryRowContext(ctx, `
            SELECT COUNT(*) FROM notifications
            WHERE dedupe_key LIKE $1
        `, prefix).Scan(&count); err != nil {
				t.Fatal(err)
			}

			if count != notifications {
				t.Fatalf(
					"notifications=%d expected=%d",
					count, notifications,
				)
			}
		}

		// 3. Failure must roll back the entire transition.
		check(true, baseline, 0)

		// 4. A healthy entry must progress while the failed entry is excluded.
		var ownerNotificationBaseline int64

		if err := db.QueryRowContext(ctx, `
    SELECT COALESCE(MAX(id),0)
    FROM notifications
    WHERE user_id=$1
`, owner).Scan(&ownerNotificationBaseline); err != nil {
			t.Fatal(err)
		}

		healthyCleaner := createUser("cleaner", "solo")

		healthy, err := repo.Invite(
			ctx, owner, companyID, healthyCleaner,
			"Worker isolation fixture",
		)

		if err != nil || healthy == nil {
			t.Fatalf("healthy invitation: %+v %v", healthy, err)
		}

		setCleanerPlan(t, healthyCleaner, cleanerStandardPlan, false)

		exec(`
    UPDATE company_talent_pool
    SET eligibility_checked_at=NULL
    WHERE id=$1
`, healthy.ID)

		selectedID = 0

		processed, err = worker.processOne(
			ctx, []int64{int64(entry.ID)}, &selectedID,
		)

		if err != nil || !processed || selectedID != healthy.ID {
			t.Fatalf(
				"healthy entry isolation: processed=%v selected=%d err=%v",
				processed, selectedID, err,
			)
		}

		var healthyEligible sql.NullBool
		var healthyRevision int64
		var healthyStatus string
		var healthyNotifications int

		if err := db.QueryRowContext(ctx, `
    SELECT last_subscription_eligible,
           eligibility_revision,status
    FROM company_talent_pool
    WHERE id=$1
`, healthy.ID).Scan(
			&healthyEligible,
			&healthyRevision,
			&healthyStatus,
		); err != nil {
			t.Fatal(err)
		}

		if !healthyEligible.Valid ||
			!healthyEligible.Bool ||
			healthyRevision != 1 ||
			healthyStatus != "pending" {
			t.Fatalf(
				"healthy eligibility=%+v revision=%d status=%s",
				healthyEligible, healthyRevision, healthyStatus,
			)
		}

		if err := db.QueryRowContext(ctx, `
    SELECT COUNT(*) FROM notifications
    WHERE dedupe_key LIKE $1
`, fmt.Sprintf(
			"talent-pool-eligibility:%d:%%", healthy.ID,
		)).Scan(&healthyNotifications); err != nil {
			t.Fatal(err)
		}

		if healthyNotifications != 2 {
			t.Fatalf("healthy notifications=%d", healthyNotifications)
		}

		check(true, baseline, 0)

		t.Log("healthy worker entry progressed while failed entry remained isolated")

		exec(`
    DELETE FROM notifications
    WHERE user_id=$1
      AND id>$2
      AND type='talent_pool'
`, owner, ownerNotificationBaseline)

		// Remove the additional invitation and its eligibility notifications.
		exec(`
    DELETE FROM notifications
    WHERE dedupe_key LIKE $1
`, fmt.Sprintf(
			"talent-pool-eligibility:%d:%%", healthy.ID,
		))

		exec(`
    DELETE FROM notifications
    WHERE user_id=$1
`, healthyCleaner)

		exec(`
    DELETE FROM company_talent_pool
    WHERE id=$1
`, healthy.ID)

		exec(`
    DELETE FROM user_subscriptions
    WHERE user_id=$1
`, healthyCleaner)

		// 5. Remove the injected failure and retry.
		cleanup()

		processed, err = worker.ProcessOne(ctx)
		if err != nil || !processed {
			t.Fatalf("recovery: processed=%v err=%v", processed, err)
		}

		check(false, baseline+1, 2)

		// 6. Retry cannot duplicate successful notifications.
		exec(`
        UPDATE company_talent_pool
        SET eligibility_checked_at=NULL
        WHERE id=$1
    `, entry.ID)

		processed, err = worker.ProcessOne(ctx)
		if err != nil || !processed {
			t.Fatalf("idempotent retry: %v %v", processed, err)
		}

		check(false, baseline+1, 2)

		// 7. Restore eligibility and preserve membership.
		setCleanerPlan(t, cleaner, cleanerStandardPlan, false)

		exec(`
        UPDATE company_talent_pool
        SET eligibility_checked_at=NULL
        WHERE id=$1
    `, entry.ID)

		processed, err = worker.ProcessOne(ctx)
		if err != nil || !processed {
			t.Fatalf("restoration: %v %v", processed, err)
		}

		check(true, baseline+2, 4)

		// 8. Restore notification fixture conditions.
		exec(`
        DELETE FROM notifications
        WHERE dedupe_key LIKE $1
    `, prefix)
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

		if err != nil || notifications != 11 {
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

	if !t.Run("commercial_06_subscription_activation_and_expiry", func(t *testing.T) {
		entries, err := repo.List(ctx, owner, companyID)
		if err != nil {
			t.Fatal(err)
		}

		for _, e := range entries {
			if e.Status != "pending" {
				continue
			}

			if e.CleanerSubscriptionEligible || !e.SubscriptionRequired {
				t.Fatalf("expected free cleaner: %+v", e)
			}

			if _, err := repo.Respond(
				ctx, e.CleanerID, e.ID, true,
			); !errors.Is(err, ErrCleanerTalentSubscription) {
				t.Fatalf("free acceptance: %v", err)
			}

			setCleanerPlan(t, e.CleanerID, cleanerStandardPlan, true)

			if _, err := repo.Respond(
				ctx, e.CleanerID, e.ID, true,
			); !errors.Is(err, ErrCleanerTalentSubscription) {
				t.Fatalf("expired acceptance: %v", err)
			}

			setCleanerPlan(t, e.CleanerID, cleanerPremiumPlan, false)

			accepted, err := repo.Respond(
				ctx, e.CleanerID, e.ID, true,
			)

			if err != nil || accepted == nil ||
				accepted.Status != "accepted" ||
				!accepted.CleanerSubscriptionEligible ||
				accepted.CleanerSubscriptionTier != "premium" {
				t.Fatalf("premium cleaner acceptance: %+v %v", accepted, err)
			}

			setCleanerPlan(t, e.CleanerID, cleanerPremiumPlan, true)

			history, err := repo.List(ctx, e.CleanerID, 0)
			if err != nil || len(history) != 1 ||
				history[0].Status != "accepted" ||
				history[0].CleanerSubscriptionEligible {
				t.Fatalf("expired membership history: %+v %v", history, err)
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
