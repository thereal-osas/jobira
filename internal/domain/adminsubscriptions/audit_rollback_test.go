package adminsubscriptions

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestSubscriptionAuditFailureRollsBack(t *testing.T) {
	auditErr := errors.New("audit storage unavailable")

	tests := []struct {
		name       string
		action     string
		targetType string
		targetID   uint
		prepare    func(sqlmock.Sqlmock)
		execute    func(*SQLRepository) error
	}{
		{
			name:       "create plan",
			action:     "subscription.plan.create",
			targetType: "subscription_plan",
			targetID:   10,
			prepare: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("INSERT INTO subscription_plans").
					WillReturnRows(sqlmock.NewRows([]string{
						"id", "is_active", "created_at", "updated_at",
					}).AddRow(10, true, time.Now(), time.Now()))
			},
			execute: func(repo *SQLRepository) error {
				return repo.CreatePlan(
					subscriptionAuditTestContext(),
					&AdminSubscriptionPlan{
						Name:             "Standard",
						RoleType:         "cleaner",
						PricePence:       1799,
						BillingInterval:  "monthly",
						CleanerSeatLimit: 1,
					},
				)
			},
		},
		{
			name:       "update plan",
			action:     "subscription.plan.update",
			targetType: "subscription_plan",
			targetID:   2,
			prepare: func(mock sqlmock.Sqlmock) {
				expectAuditPlanLock(mock)
				mock.ExpectExec("UPDATE subscription_plans").
					WillReturnResult(sqlmock.NewResult(0, 1))
			},
			execute: func(repo *SQLRepository) error {
				return repo.UpdatePlan(
					subscriptionAuditTestContext(),
					&AdminSubscriptionPlan{
						ID:               2,
						Name:             "Premium",
						RoleType:         "cleaner",
						PricePence:       2499,
						BillingInterval:  "monthly",
						CleanerSeatLimit: 1,
						IsActive:         true,
					},
				)
			},
		},
		{
			name:       "disable plan",
			action:     "subscription.plan.disable",
			targetType: "subscription_plan",
			targetID:   2,
			prepare: func(mock sqlmock.Sqlmock) {
				expectAuditPlanLock(mock)
				mock.ExpectExec("UPDATE subscription_plans").
					WillReturnResult(sqlmock.NewResult(0, 1))
			},
			execute: func(repo *SQLRepository) error {
				return repo.DisablePlan(
					subscriptionAuditTestContext(), 2,
				)
			},
		},
		{
			name:       "update user subscription",
			action:     "subscription.user.update",
			targetType: "user",
			targetID:   8,
			prepare: func(mock sqlmock.Sqlmock) {
				mock.ExpectQuery("SELECT id FROM users").
					WithArgs(uint(8)).
					WillReturnRows(
						sqlmock.NewRows([]string{"id"}).AddRow(8),
					)

				mock.ExpectQuery("SELECT stripe_subscription_id").
					WithArgs(uint(8)).
					WillReturnRows(sqlmock.NewRows([]string{
						"stripe_subscription_id",
						"plan_id",
						"status",
						"current_period_start",
						"current_period_end",
					}).AddRow(nil, 2, "active", nil, nil))

				mock.ExpectQuery("SELECT billing_interval FROM subscription_plans").
					WithArgs(uint(2)).
					WillReturnRows(
						sqlmock.NewRows([]string{"billing_interval"}).
							AddRow("monthly"),
					)

				mock.ExpectExec("INSERT INTO user_subscriptions").
					WillReturnResult(sqlmock.NewResult(1, 1))
			},
			execute: func(repo *SQLRepository) error {
				return repo.CreateOrUpdateUserSubscription(
					subscriptionAuditTestContext(),
					8, 2, "active",
				)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			mock.ExpectBegin()

			tt.prepare(mock)

			mock.ExpectExec("INSERT INTO admin_audit_logs").
				WithArgs(
					uint(99),
					tt.action,
					tt.targetType,
					tt.targetID,
					"",
					sqlmock.AnyArg(),
					sqlmock.AnyArg(),
				).
				WillReturnError(auditErr)

			mock.ExpectRollback()

			err = tt.execute(repo)

			if !errors.Is(err, auditErr) {
				t.Fatalf("expected audit failure, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func expectAuditPlanLock(mock sqlmock.Sqlmock) {
	mock.ExpectQuery("SELECT name,.*FROM subscription_plans.*FOR UPDATE").
		WithArgs(uint(2)).
		WillReturnRows(sqlmock.NewRows([]string{
			"name",
			"role_type",
			"price_pence",
			"billing_interval",
			"application_limit",
			"job_post_limit",
			"cleaner_seat_limit",
			"is_active",
		}).AddRow(
			"Standard", "cleaner", 1799,
			"monthly", 50, 0, 1, true,
		))
}

func TestSubscriptionMutationsRequireAdministrator(t *testing.T) {
	tests := []struct {
		name    string
		execute func(*SQLRepository) error
	}{
		{
			name: "create plan",
			execute: func(repo *SQLRepository) error {
				return repo.CreatePlan(
					context.Background(),
					&AdminSubscriptionPlan{},
				)
			},
		},
		{
			name: "update plan",
			execute: func(repo *SQLRepository) error {
				return repo.UpdatePlan(
					context.Background(),
					&AdminSubscriptionPlan{ID: 2},
				)
			},
		},
		{
			name: "disable plan",
			execute: func(repo *SQLRepository) error {
				return repo.DisablePlan(context.Background(), 2)
			},
		},
		{
			name: "update user subscription",
			execute: func(repo *SQLRepository) error {
				return repo.CreateOrUpdateUserSubscription(
					context.Background(), 8, 2, "active",
				)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			repo := NewSQLRepository(db)

			err = tt.execute(repo)

			if !errors.Is(err, ErrAdminIdentityRequired) {
				t.Fatalf("expected administrator identity error, got %v", err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
