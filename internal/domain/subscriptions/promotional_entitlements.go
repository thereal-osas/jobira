package subscriptions

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

type promotionalEntitlementReader interface {
	GetPromotionalEntitlements(
		context.Context,
		uint,
	) (*Entitlements, error)
}

func buildPromotionalEntitlements(
	access commercialpolicy.PromotionalStandardAccess,
	plan *SubscriptionPlan,
) *Entitlements {
	if !access.Granted ||
		plan == nil ||
		!eligibleEntitlementPlan(plan) ||
		plan.SubscriptionTier != SubscriptionTierStandard ||
		plan.PlanType != access.Family ||
		plan.BillingInterval != BillingIntervalMonthly {
		return nil
	}

	result := &Entitlements{
		PlanID:           plan.ID,
		PlanName:         plan.Name,
		PlanType:         plan.PlanType,
		RoleType:         plan.RoleType,
		SubscriptionTier: SubscriptionTierStandard,
		BillingInterval:  plan.BillingInterval,
		Status:           "promotional",
		IsPromotional:    true,

		PostingIncluded: access.UnlimitedJobPosting,
		CanApply:        access.UnlimitedApplications,
		CanPostJob:      access.UnlimitedJobPosting,

		UnlimitedApplications: access.UnlimitedApplications,
		UnlimitedJobPosting:   access.UnlimitedJobPosting,
		LeaderboardEnabled:    access.LeaderboardEnabled,
		JobRadarEnabled:       access.JobRadarEnabled,
		JobPulseEnabled:       access.JobPulseEnabled,
		AnalyticsEnabled:      access.AnalyticsEnabled,

		TeamManagement:      plan.TeamManagement,
		RecruitmentTools:    plan.RecruitmentTools,
		DomesticOnly:        plan.DomesticOnly,
		RebookingEnabled:    plan.RebookingEnabled,
		MyCleanersEnabled:   plan.MyCleanersEnabled,
		CompanyProfile:      plan.CompanyProfile,
		SharedTeamProfile:   plan.SharedTeamProfile,
		ApplicantManagement: plan.ApplicantManagement,

		IncludePermanentSeats:        access.IncludedWorkspaceMembers,
		ExtraPermanentSeatPricePence: 0,
	}

	if result.CanApply {
		result.ApplicationLimit = plan.ApplicationLimit
	}

	if result.CanPostJob {
		result.JobPostLimit = plan.JobPostLimit
	}

	return result
}

func (r *SQLRepository) GetPromotionalEntitlements(
	ctx context.Context,
	userID uint,
) (*Entitlements, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	var role, family, accountStatus string
	var enabled bool
	var launchStart sql.NullTime
	var planID uint
	var databaseNow time.Time

	err := r.db.QueryRowContext(ctx, `
        SELECT
            u.role,
            COALESCE(u.account_family, ''),
            u.account_status,
            COALESCE(pas.launch_grace_enabled, false),
            pas.launch_grace_started_at,
            sp.id,
            NOW() AT TIME ZONE 'UTC'
        FROM users u
        JOIN subscription_plans sp
          ON sp.role_type = u.role
         AND sp.plan_type = u.account_family
         AND sp.subscription_tier = 'standard'
         AND sp.billing_interval = 'monthly'
         AND sp.is_active = true
        CROSS JOIN LATERAL (
            SELECT
                launch_grace_enabled,
                launch_grace_started_at
            FROM platform_access_settings
            ORDER BY id DESC
            LIMIT 1
        ) pas
        WHERE u.id = $1
          AND u.account_status = 'active'
          AND NOT EXISTS (
              SELECT 1
              FROM user_subscriptions us
              JOIN subscription_plans paid
                ON paid.id = us.plan_id
              WHERE us.user_id = u.id
                AND paid.role_type = u.role
                AND paid.plan_type = u.account_family
                AND us.status = 'active'
                AND us.current_period_end >
                    (NOW() AT TIME ZONE 'UTC')
                AND (
                    us.cancel_at IS NULL
                    OR us.cancel_at >
                        (NOW() AT TIME ZONE 'UTC')
                )
          )
    `, userID).Scan(
		&role,
		&family,
		&accountStatus,
		&enabled,
		&launchStart,
		&planID,
		&databaseNow,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}

	if err != nil {
		return nil, err
	}

	if !launchStart.Valid {
		return nil, nil
	}

	phase := commercialpolicy.ResolvePromotionalPhase(
		enabled,
		launchStart.Time,
		databaseNow,
	)

	access := commercialpolicy.ResolvePromotionalStandardAccess(
		role,
		family,
		accountStatus,
		phase,
		true,
		false,
	)

	if !access.Granted {
		return nil, nil
	}

	plan, err := r.GetPlanByID(ctx, planID)
	if err != nil {
		return nil, err
	}

	if plan == nil || plan.RoleType != role {
		return nil, nil
	}

	return buildPromotionalEntitlements(access, plan), nil
}
