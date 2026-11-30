package subscriptions

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

type replacementSecurityPlan struct {
	id     uint
	family string
	role   string
}

func replacementSecurityPlans() []replacementSecurityPlan {
	return []replacementSecurityPlan{
		{11, "solo", "cleaner"},
		{13, "duo", "cleaner"},
		{15, "small_team", "cleaner"},
		{3, "company", "company"},
		{18, "recruiter", "recruiter"},
		{9, "household", "client"},
	}
}

func assertReplacementBlocked(
	t *testing.T,
	repo *MockRepository,
	planID uint,
) {
	t.Helper()

	service := NewService(repo)

	result, err := service.CreateOrUpdate(
		context.Background(),
		10,
		CreateSubscriptionRequest{
			PlanID: planID,
		},
	)

	if result != nil {
		t.Fatal("unexpected subscription")
	}

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if repo.lastCreateUserID != 0 ||
		repo.lastCreatePlanID != 0 ||
		repo.lastCreateStatus != "" {
		t.Fatal("unauthorised subscription mutation")
	}
}

func TestReplacementSecurityAccountFamilies(t *testing.T) {
	for _, plan := range replacementSecurityPlans() {
		t.Run(plan.family, func(t *testing.T) {
			repo := &MockRepository{
				plan: &SubscriptionPlan{
					ID:       plan.id,
					PlanType: plan.family,
					RoleType: plan.role,
					IsActive: true,
				},
			}

			assertReplacementBlocked(t, repo, plan.id)
		})
	}
}

func TestReplacementSecurityExistingPaidPlans(t *testing.T) {
	for _, plan := range replacementSecurityPlans() {
		t.Run(plan.family, func(t *testing.T) {
			existingPlanID := uint(11)

			repo := &MockRepository{
				plan: &SubscriptionPlan{
					ID:       plan.id,
					PlanType: plan.family,
					RoleType: plan.role,
					IsActive: true,
				},
				subscription: &UserSubscription{
					UserID: 10,
					PlanID: &existingPlanID,
					Status: "active",
				},
			}

			assertReplacementBlocked(t, repo, plan.id)
		})
	}
}

func TestReplacementSecurityLifecycleStates(t *testing.T) {
	states := []string{
		"active",
		"trial",
		"expired",
		"cancelled",
		"past_due",
		"none",
	}

	for _, state := range states {
		t.Run(state, func(t *testing.T) {
			planID := uint(11)

			repo := &MockRepository{
				plan: &SubscriptionPlan{
					ID:       17,
					PlanType: "company",
					RoleType: "company",
					IsActive: true,
				},
				subscription: &UserSubscription{
					UserID: 10,
					PlanID: &planID,
					Status: state,
				},
			}

			assertReplacementBlocked(t, repo, 17)
		})
	}
}

func TestReplacementSecurityHTTPAccountFamilies(t *testing.T) {
	for _, plan := range replacementSecurityPlans() {
		t.Run(plan.family, func(t *testing.T) {
			repo := &MockRepository{
				plan: &SubscriptionPlan{
					ID:       plan.id,
					PlanType: plan.family,
					RoleType: plan.role,
					IsActive: true,
				},
			}

			router := newSubscriptionsTestRouter(
				repo,
				10,
				"user",
			)

			body := fmt.Sprintf(
				`{"plan_id":%d}`,
				plan.id,
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/subscriptions/me",
				bytes.NewBufferString(body),
			)

			res := httptest.NewRecorder()
			router.ServeHTTP(res, req)

			if res.Code != http.StatusForbidden {
				t.Fatalf(
					"expected 403 got %d: %s",
					res.Code,
					res.Body.String(),
				)
			}

			if repo.lastCreateUserID != 0 ||
				repo.lastCreatePlanID != 0 ||
				repo.lastCreateStatus != "" {
				t.Fatal("HTTP subscription mutation bypass")
			}
		})
	}
}
