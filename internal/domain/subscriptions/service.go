package subscriptions

import (
	"context"
	"strings"
	"time"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) ListPlans(ctx context.Context) ([]SubscriptionPlan, error) {
	return s.repo.ListPlans(ctx)
}

func (s *Service) GetMine(ctx context.Context, userID uint) (*UserSubscription, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.GetByUserID(ctx, userID)
}

func (s *Service) CreateOrUpdate(ctx context.Context, userID uint, req CreateSubscriptionRequest) (*UserSubscription, error) {
	if userID == 0 || req.PlanID == 0 {
		return nil, ErrInvalidInput
	}

	if _, err := s.repo.GetPlanByID(ctx, req.PlanID); err != nil {
		return nil, err
	}

	return nil, ErrBillingManagedSubscription
}

func (s *Service) UpdateStatus(ctx context.Context, userID uint, req UpdateSubscriptionStatusRequest) error {
	req.Status = strings.TrimSpace(req.Status)

	if userID == 0 || req.Status == "" {
		return ErrInvalidInput
	}

	if !isAllowedStatus(req.Status) {
		return ErrInvalidStatus
	}

	return ErrBillingManagedSubscription
}

func (s *Service) GetEntitlements(
	ctx context.Context,
	userID uint,
) (*Entitlements, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	if reader, ok := s.repo.(promotionalEntitlementReader); ok {
		promotional, promoErr := reader.GetPromotionalEntitlements(
			ctx,
			userID,
		)
		if promoErr != nil {
			return nil, promoErr
		}
		if promotional != nil {
			return promotional, nil
		}
	}

	subscription, err := s.repo.GetByUserID(
		ctx,
		userID,
	)
	if err != nil {
		return nil, err
	}

	if subscription.PlanID == nil ||
		*subscription.PlanID == 0 {
		return nil, ErrPlanNotFound
	}

	plan, err := s.repo.GetPlanByID(
		ctx,
		*subscription.PlanID,
	)
	if err != nil {
		return nil, err
	}

	hasAccess := eligibleSubscriptionEntitlement(subscription, plan, time.Now().UTC())

	entitlements := &Entitlements{
		PlanID:           plan.ID,
		PlanName:         plan.Name,
		PlanType:         plan.PlanType,
		SubscriptionTier: plan.SubscriptionTier,
		RoleType:         plan.RoleType,
		BillingInterval:  plan.BillingInterval,
		Status:           subscription.Status,

		ApplicationLimit: plan.ApplicationLimit,
		JobPostLimit:     plan.JobPostLimit,

		PostingIncluded:   hasAccess && plan.PostingIncluded,
		AnalyticsEnabled:  hasAccess && plan.AnalyticsEnabled,
		TeamManagement:    hasAccess && plan.TeamManagement,
		RecruitmentTools:  hasAccess && plan.RecruitmentTools,
		DomesticOnly:      hasAccess && plan.DomesticOnly,
		JobPulseEnabled:   hasAccess && plan.JobPulseEnabled,
		RebookingEnabled:  hasAccess && plan.RebookingEnabled,
		MyCleanersEnabled: hasAccess && plan.MyCleanersEnabled,
		CompanyProfile:    hasAccess && plan.CompanyProfile,
		SharedTeamProfile: hasAccess && plan.SharedTeamProfile,
		ApplicantManagement: hasAccess &&
			plan.ApplicantManagement,

		IncludePermanentSeats: plan.IncludePermanentSeats,
		ExtraPermanentSeatPricePence: plan.
			ExtraPermanentSeatPricePence,

		IsTrial:  subscription.Status == "trial",
		IsActive: subscription.Status == "active",
	}

	// Application access requires an active/trial subscription
	// and a plan that permits applications.
	entitlements.CanApply =
		hasAccess &&
			plan.ApplicationLimit != 0

	// PostingIncluded is the authoritative entitlement for
	// subscribers whose plan includes job posting.
	entitlements.CanPostJob =
		hasAccess &&
			plan.PostingIncluded

	if !hasAccess {
		entitlements.IsActive = false
		entitlements.IsTrial = false
		entitlements.ApplicationLimit = 0
		entitlements.JobPostLimit = 0
		entitlements.IncludePermanentSeats = 0
		entitlements.ExtraPermanentSeatPricePence = 0
	}

	applyCommercialEntitlements(entitlements, plan, hasAccess)
	return entitlements, nil
}

func isAllowedStatus(status string) bool {
	switch status {
	case "trial", "active", "past_due", "cancelled", "expired":
		return true
	default:
		return false
	}
}
