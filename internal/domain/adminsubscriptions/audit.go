package adminsubscriptions

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

var ErrAdminIdentityRequired = errors.New("authenticated administrator required")

func requireAuditAdmin(ctx context.Context) (uint, error) {
	user, err := identity.FromContext(ctx)
	if err != nil || user.UserID == 0 || user.Role != "admin" {
		return 0, ErrAdminIdentityRequired
	}

	return user.UserID, nil
}

func subscriptionPlanAuditState(plan *AdminSubscriptionPlan) map[string]string {
	return map[string]string{
		"name":               plan.Name,
		"role_type":          plan.RoleType,
		"price_pence":        strconv.Itoa(plan.PricePence),
		"billing_interval":   plan.BillingInterval,
		"application_limit":  strconv.Itoa(plan.ApplicationLimit),
		"job_post_limit":     strconv.Itoa(plan.JobPostLimit),
		"cleaner_seat_limit": strconv.Itoa(plan.CleanerSeatLimit),
		"is_active":          strconv.FormatBool(plan.IsActive),
	}
}

func lockSubscriptionPlan(
	ctx context.Context,
	tx *sql.Tx,
	planID uint,
) (*AdminSubscriptionPlan, error) {
	plan := &AdminSubscriptionPlan{ID: planID}

	err := tx.QueryRowContext(ctx, `
        SELECT name,
               role_type,
               price_pence,
               billing_interval,
               application_limit,
               job_post_limit,
               cleaner_seat_limit,
               is_active
        FROM subscription_plans
        WHERE id = $1
        FOR UPDATE
    `, planID).Scan(
		&plan.Name,
		&plan.RoleType,
		&plan.PricePence,
		&plan.BillingInterval,
		&plan.ApplicationLimit,
		&plan.JobPostLimit,
		&plan.CleanerSeatLimit,
		&plan.IsActive,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPlanNotFound
	}

	if err != nil {
		return nil, err
	}

	return plan, nil
}

func recordSubscriptionAudit(
	ctx context.Context,
	tx *sql.Tx,
	adminID uint,
	action string,
	targetType string,
	targetID uint,
	previousState map[string]string,
	newState map[string]string,
) error {
	return adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID:   adminID,
		Action:        action,
		TargetType:    targetType,
		TargetID:      targetID,
		PreviousState: previousState,
		NewState:      newState,
	})
}
