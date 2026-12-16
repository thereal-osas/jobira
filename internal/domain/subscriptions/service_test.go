package subscriptions

import (
	"context"
	"errors"
	"testing"
	"time"
)

type MockRepository struct {
	plans        []SubscriptionPlan
	plan         *SubscriptionPlan
	subscription *UserSubscription

	listPlansErr      error
	getPlanErr        error
	createOrUpdateErr error
	getByUserErr      error
	updateStatusErr   error

	lastCreateUserID uint
	lastCreatePlanID uint
	lastCreateStatus string

	lastUpdateUserID uint
	lastUpdateStatus string
}

func (m *MockRepository) ListPlans(
	ctx context.Context,
) ([]SubscriptionPlan, error) {
	if m.listPlansErr != nil {
		return nil, m.listPlansErr
	}

	return m.plans, nil
}

func (m *MockRepository) GetPlanByID(
	ctx context.Context,
	id uint,
) (*SubscriptionPlan, error) {
	if m.getPlanErr != nil {
		return nil, m.getPlanErr
	}

	return m.plan, nil
}

func (m *MockRepository) CreateOrUpdateUserSubscription(
	ctx context.Context,
	userID uint,
	planID uint,
	status string,
) (*UserSubscription, error) {
	m.lastCreateUserID = userID
	m.lastCreatePlanID = planID
	m.lastCreateStatus = status

	if m.createOrUpdateErr != nil {
		return nil, m.createOrUpdateErr
	}

	return m.subscription, nil
}

func (m *MockRepository) GetByUserID(
	ctx context.Context,
	userID uint,
) (*UserSubscription, error) {
	if m.getByUserErr != nil {
		return nil, m.getByUserErr
	}

	return m.subscription, nil
}

func (m *MockRepository) UpdateStatus(
	ctx context.Context,
	userID uint,
	status string,
) error {
	m.lastUpdateUserID = userID
	m.lastUpdateStatus = status

	return m.updateStatusErr
}

func TestNewService(t *testing.T) {
	repo := &MockRepository{}

	service := NewService(repo)

	if service == nil {
		t.Fatal("expected service")
	}

	if service.repo != repo {
		t.Fatal("expected repository assigned")
	}
}

func TestListPlans_Success(t *testing.T) {
	service := NewService(
		&MockRepository{
			plans: []SubscriptionPlan{
				{
					ID:   1,
					Name: "Launch",
				},
				{
					ID:   2,
					Name: "Standard",
				},
			},
		},
	)

	plans, err := service.ListPlans(
		context.Background(),
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(plans) != 2 {
		t.Fatalf(
			"expected 2 plans got %d",
			len(plans),
		)
	}
}

func TestListPlans_RepositoryError(t *testing.T) {
	listErr := errors.New("list failed")

	service := NewService(
		&MockRepository{
			listPlansErr: listErr,
		},
	)

	_, err := service.ListPlans(
		context.Background(),
	)

	if !errors.Is(err, listErr) {
		t.Fatalf(
			"expected list error got %v",
			err,
		)
	}
}

func TestGetMine_InvalidUserID(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	subscription, err := service.GetMine(
		context.Background(),
		0,
	)

	if subscription != nil {
		t.Fatal("expected nil subscription")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestGetMine_Success(t *testing.T) {
	expected := &UserSubscription{
		ID:     1,
		UserID: 10,
		Status: "active",
	}

	service := NewService(
		&MockRepository{
			subscription: expected,
		},
	)

	result, err := service.GetMine(
		context.Background(),
		10,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result != expected {
		t.Fatal("expected subscription")
	}
}

func TestGetMine_RepositoryError(t *testing.T) {
	repositoryErr := errors.New("lookup failed")

	service := NewService(
		&MockRepository{
			getByUserErr: repositoryErr,
		},
	)

	_, err := service.GetMine(
		context.Background(),
		10,
	)

	if !errors.Is(err, repositoryErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestCreateOrUpdate_InvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		userID uint
		planID uint
	}{
		{
			name:   "zero user",
			userID: 0,
			planID: 1,
		},
		{
			name:   "zero plan",
			userID: 1,
			planID: 0,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(
				&MockRepository{},
			)

			subscription, err := service.CreateOrUpdate(
				context.Background(),
				test.userID,
				CreateSubscriptionRequest{
					PlanID: test.planID,
				},
			)

			if subscription != nil {
				t.Fatal(
					"expected nil subscription",
				)
			}

			if !errors.Is(
				err,
				ErrInvalidInput,
			) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestCreateOrUpdate_PlanNotFound(t *testing.T) {
	service := NewService(
		&MockRepository{
			getPlanErr: ErrPlanNotFound,
		},
	)

	subscription, err := service.CreateOrUpdate(
		context.Background(),
		1,
		CreateSubscriptionRequest{
			PlanID: 999,
		},
	)

	if subscription != nil {
		t.Fatal(
			"expected nil subscription",
		)
	}

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf(
			"expected ErrPlanNotFound got %v",
			err,
		)
	}
}

func TestCreateOrUpdate_PlanLookupError(
	t *testing.T,
) {
	lookupErr := errors.New("lookup failed")

	service := NewService(
		&MockRepository{
			getPlanErr: lookupErr,
		},
	)

	_, err := service.CreateOrUpdate(
		context.Background(),
		1,
		CreateSubscriptionRequest{
			PlanID: 2,
		},
	)

	if !errors.Is(err, lookupErr) {
		t.Fatalf(
			"expected lookup error got %v",
			err,
		)
	}
}

func TestCreateOrUpdate_BlocksSelfAssignedSubscription(t *testing.T) {
	repo := &MockRepository{
		plan: &SubscriptionPlan{
			ID:   2,
			Name: "Standard",
		},
	}

	service := NewService(repo)

	result, err := service.CreateOrUpdate(
		context.Background(),
		10,
		CreateSubscriptionRequest{PlanID: 2},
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
		t.Fatal("unauthorised repository mutation")
	}
}

func TestCreateOrUpdate_BlocksRepositoryMutation(t *testing.T) {
	repo := &MockRepository{
		plan:              &SubscriptionPlan{ID: 1},
		createOrUpdateErr: errors.New("create failed"),
	}

	service := NewService(repo)

	result, err := service.CreateOrUpdate(
		context.Background(),
		1,
		CreateSubscriptionRequest{PlanID: 1},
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
		t.Fatal("repository mutation must not be called")
	}
}

func TestUpdateStatus_InvalidInput(t *testing.T) {
	tests := []struct {
		name   string
		userID uint
		status string
	}{
		{
			name:   "zero user",
			userID: 0,
			status: "active",
		},
		{
			name:   "empty status",
			userID: 1,
			status: "",
		},
		{
			name:   "whitespace status",
			userID: 1,
			status: "   ",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			service := NewService(
				&MockRepository{},
			)

			err := service.UpdateStatus(
				context.Background(),
				test.userID,
				UpdateSubscriptionStatusRequest{
					Status: test.status,
				},
			)

			if !errors.Is(
				err,
				ErrInvalidInput,
			) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestUpdateStatus_InvalidStatus(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	err := service.UpdateStatus(
		context.Background(),
		1,
		UpdateSubscriptionStatusRequest{
			Status: "banana",
		},
	)

	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf(
			"expected ErrInvalidStatus got %v",
			err,
		)
	}
}

func TestUpdateStatus_Success(t *testing.T) {
	repo := &MockRepository{}
	service := NewService(repo)

	err := service.UpdateStatus(
		context.Background(),
		10,
		UpdateSubscriptionStatusRequest{
			Status: "  active  ",
		},
	)

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if repo.lastUpdateUserID != 0 ||
		repo.lastUpdateStatus != "" {
		t.Fatal("unauthorised repository mutation")
	}
}

func TestUpdateStatus_RepositoryError(t *testing.T) {
	repo := &MockRepository{
		updateStatusErr: errors.New("update failed"),
	}

	service := NewService(repo)

	err := service.UpdateStatus(
		context.Background(),
		10,
		UpdateSubscriptionStatusRequest{
			Status: "cancelled",
		},
	)

	if !errors.Is(err, ErrBillingManagedSubscription) {
		t.Fatalf("expected billing protection, got %v", err)
	}

	if repo.lastUpdateUserID != 0 ||
		repo.lastUpdateStatus != "" {
		t.Fatal("repository must not be called")
	}
}

func TestGetEntitlements_InvalidUserID(t *testing.T) {
	service := NewService(
		&MockRepository{},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		0,
	)

	if entitlements != nil {
		t.Fatal("expected nil entitlements")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestGetEntitlements_SubscriptionLookupError(
	t *testing.T,
) {
	lookupErr := errors.New(
		"subscription lookup failed",
	)

	service := NewService(
		&MockRepository{
			getByUserErr: lookupErr,
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		10,
	)

	if entitlements != nil {
		t.Fatal("expected nil entitlements")
	}

	if !errors.Is(err, lookupErr) {
		t.Fatalf(
			"expected subscription lookup error got %v",
			err,
		)
	}
}

func TestGetEntitlements_NoPlanID(t *testing.T) {
	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:     1,
				UserID: 10,
				Status: "active",
				PlanID: nil,
			},
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		10,
	)

	if entitlements != nil {
		t.Fatal("expected nil entitlements")
	}

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf(
			"expected ErrPlanNotFound got %v",
			err,
		)
	}
}

func TestGetEntitlements_ZeroPlanID(t *testing.T) {
	planID := uint(0)

	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:     1,
				UserID: 10,
				Status: "active",
				PlanID: &planID,
			},
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		10,
	)

	if entitlements != nil {
		t.Fatal("expected nil entitlements")
	}

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf(
			"expected ErrPlanNotFound got %v",
			err,
		)
	}
}

func TestGetEntitlements_PlanLookupError(
	t *testing.T,
) {
	planID := uint(3)
	lookupErr := errors.New("plan lookup failed")

	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:     1,
				UserID: 10,
				PlanID: &planID,
				Status: "active",
			},
			getPlanErr: lookupErr,
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		10,
	)

	if entitlements != nil {
		t.Fatal("expected nil entitlements")
	}

	if !errors.Is(err, lookupErr) {
		t.Fatalf(
			"expected plan lookup error got %v",
			err,
		)
	}
}

func TestGetEntitlements_ActiveCleaningCompany(
	t *testing.T,
) {
	planID := uint(3)

	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:               1,
				UserID:           10,
				PlanID:           &planID,
				Status:           "active",
				CurrentPeriodEnd: entitlementTestTimePointer(time.Now().UTC().Add(24 * time.Hour)),
			},
			plan: &SubscriptionPlan{
				IsActive:        true,
				ID:              3,
				Name:            "Cleaning Company Monthly",
				RoleType:        "company",
				PlanType:        "company",
				PricePence:      2500,
				BillingInterval: "monthly",

				ApplicationLimit: 999999,
				JobPostLimit:     999999,
				CleanerSeatLimit: 3,

				PostingIncluded:     true,
				AnalyticsEnabled:    true,
				TeamManagement:      true,
				RecruitmentTools:    false,
				DomesticOnly:        false,
				JobPulseEnabled:     true,
				RebookingEnabled:    true,
				MyCleanersEnabled:   false,
				CompanyProfile:      true,
				SharedTeamProfile:   true,
				ApplicantManagement: true,

				IncludePermanentSeats:        3,
				ExtraPermanentSeatPricePence: 299,
			},
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		10,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if entitlements == nil {
		t.Fatal("expected entitlements")
	}

	if entitlements.PlanID != 3 {
		t.Fatalf(
			"expected plan ID 3 got %d",
			entitlements.PlanID,
		)
	}

	if entitlements.PlanType != "company" {
		t.Fatalf(
			"expected company plan got %q",
			entitlements.PlanType,
		)
	}

	if !entitlements.IsActive {
		t.Fatal("expected active subscription")
	}

	if entitlements.IsTrial {
		t.Fatal("did not expect trial subscription")
	}

	if !entitlements.CanApply {
		t.Fatal("expected company to be able to apply")
	}

	if !entitlements.CanPostJob {
		t.Fatal("expected company to be able to post jobs")
	}

	if !entitlements.PostingIncluded {
		t.Fatal("expected posting included")
	}

	if !entitlements.AnalyticsEnabled {
		t.Fatal("expected analytics enabled")
	}

	if !entitlements.TeamManagement {
		t.Fatal("expected team management")
	}

	if !entitlements.CompanyProfile {
		t.Fatal("expected company profile")
	}

	if !entitlements.SharedTeamProfile {
		t.Fatal("expected shared team profile")
	}

	if !entitlements.ApplicantManagement {
		t.Fatal("expected applicant management")
	}

	if entitlements.RecruitmentTools {
		t.Fatal(
			"did not expect recruiter-specific tools",
		)
	}

	if entitlements.IncludePermanentSeats != 3 {
		t.Fatalf(
			"expected 3 permanent seats got %d",
			entitlements.IncludePermanentSeats,
		)
	}

	if entitlements.ExtraPermanentSeatPricePence != 299 {
		t.Fatalf(
			"expected extra seat price 299 got %d",
			entitlements.ExtraPermanentSeatPricePence,
		)
	}
}

func TestGetEntitlements_TrialSolo(
	t *testing.T,
) {
	planID := uint(11)

	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:             2,
				UserID:         20,
				PlanID:         &planID,
				Status:         "trial",
				TrialStartedAt: time.Now().UTC().Add(-24 * time.Hour),
				TrialEndsAt:    entitlementTestTimePointer(time.Now().UTC().Add(24 * time.Hour)),
			},
			plan: &SubscriptionPlan{
				IsActive:         true,
				ID:               11,
				Name:             "Solo Monthly",
				RoleType:         "cleaner",
				PlanType:         "solo",
				BillingInterval:  "monthly",
				ApplicationLimit: 999999,
				JobPostLimit:     999999,

				PostingIncluded:  true,
				AnalyticsEnabled: true,
				JobPulseEnabled:  true,
				RebookingEnabled: true,

				IncludePermanentSeats: 1,
			},
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		20,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if !entitlements.IsTrial {
		t.Fatal("expected trial subscription")
	}

	if entitlements.IsActive {
		t.Fatal("did not expect active status")
	}

	if !entitlements.CanApply {
		t.Fatal(
			"expected trial cleaner to be able to apply",
		)
	}

	if !entitlements.CanPostJob {
		t.Fatal(
			"expected trial cleaner to be able to post",
		)
	}

	if !entitlements.AnalyticsEnabled {
		t.Fatal("expected analytics during trial")
	}

	if !entitlements.JobPulseEnabled {
		t.Fatal("expected Job Pulse during trial")
	}

	if entitlements.TeamManagement {
		t.Fatal(
			"solo plan should not have team management",
		)
	}

	if entitlements.IncludePermanentSeats != 1 {
		t.Fatalf(
			"expected 1 seat got %d",
			entitlements.IncludePermanentSeats,
		)
	}
}

func TestGetEntitlements_Household(
	t *testing.T,
) {
	planID := uint(9)

	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:               3,
				UserID:           30,
				PlanID:           &planID,
				Status:           "active",
				CurrentPeriodEnd: entitlementTestTimePointer(time.Now().UTC().Add(24 * time.Hour)),
			},
			plan: &SubscriptionPlan{
				IsActive:         true,
				ID:               9,
				Name:             "Household Monthly",
				RoleType:         "client",
				PlanType:         "household",
				BillingInterval:  "monthly",
				ApplicationLimit: 0,
				JobPostLimit:     999999,

				PostingIncluded:   true,
				AnalyticsEnabled:  true,
				DomesticOnly:      true,
				RebookingEnabled:  true,
				MyCleanersEnabled: true,

				ApplicantManagement: true,
			},
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		30,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if entitlements.PlanType != "household" {
		t.Fatalf(
			"expected household got %q",
			entitlements.PlanType,
		)
	}

	if !entitlements.DomesticOnly {
		t.Fatal("expected domestic-only restriction")
	}

	if !entitlements.MyCleanersEnabled {
		t.Fatal("expected My Cleaners")
	}

	if !entitlements.RebookingEnabled {
		t.Fatal("expected rebooking")
	}

	if !entitlements.CanPostJob {
		t.Fatal(
			"expected household subscriber to post jobs",
		)
	}

	if entitlements.CanApply {
		t.Fatal(
			"household client should not apply to jobs",
		)
	}

	if entitlements.TeamManagement {
		t.Fatal(
			"household should not have team management",
		)
	}

	if entitlements.RecruitmentTools {
		t.Fatal(
			"household should not have recruitment tools",
		)
	}
}

func TestGetEntitlements_Recruiter(
	t *testing.T,
) {
	planID := uint(18)

	service := NewService(
		&MockRepository{
			subscription: &UserSubscription{
				ID:               4,
				UserID:           40,
				PlanID:           &planID,
				Status:           "active",
				CurrentPeriodEnd: entitlementTestTimePointer(time.Now().UTC().Add(24 * time.Hour)),
			},
			plan: &SubscriptionPlan{
				IsActive:         true,
				ID:               18,
				Name:             "Recruiter / Agency Monthly",
				RoleType:         "recruiter",
				PlanType:         "recruiter",
				BillingInterval:  "monthly",
				ApplicationLimit: 0,
				JobPostLimit:     999999,

				PostingIncluded:     true,
				AnalyticsEnabled:    true,
				RecruitmentTools:    true,
				JobPulseEnabled:     true,
				ApplicantManagement: true,

				IncludePermanentSeats:        1,
				ExtraPermanentSeatPricePence: 299,
			},
		},
	)

	entitlements, err := service.GetEntitlements(
		context.Background(),
		40,
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if !entitlements.RecruitmentTools {
		t.Fatal("expected recruitment tools")
	}

	if !entitlements.ApplicantManagement {
		t.Fatal("expected applicant management")
	}

	if !entitlements.CanPostJob {
		t.Fatal(
			"expected recruiter to be able to post jobs",
		)
	}

	if entitlements.CanApply {
		t.Fatal(
			"recruiter should not apply to cleaner jobs",
		)
	}

	if entitlements.DomesticOnly {
		t.Fatal(
			"recruiter should not be domestic-only",
		)
	}

	if entitlements.MyCleanersEnabled {
		t.Fatal(
			"recruiter should not have My Cleaners",
		)
	}

	if entitlements.CompanyProfile {
		t.Fatal(
			"recruiter should not have cleaning company profile",
		)
	}
}

func TestGetEntitlements_NoAccessStatuses(
	t *testing.T,
) {
	statuses := []string{
		"past_due",
		"cancelled",
		"expired",
	}

	for _, status := range statuses {
		t.Run(status, func(t *testing.T) {
			planID := uint(3)

			service := NewService(
				&MockRepository{
					subscription: &UserSubscription{
						ID:     5,
						UserID: 50,
						PlanID: &planID,
						Status: status,
					},
					plan: &SubscriptionPlan{
						IsActive:         true,
						ID:               3,
						Name:             "Cleaning Company Monthly",
						RoleType:         "company",
						PlanType:         "company",
						BillingInterval:  "monthly",
						ApplicationLimit: 999999,
						JobPostLimit:     999999,

						PostingIncluded:     true,
						AnalyticsEnabled:    true,
						TeamManagement:      true,
						RecruitmentTools:    true,
						DomesticOnly:        true,
						JobPulseEnabled:     true,
						RebookingEnabled:    true,
						MyCleanersEnabled:   true,
						CompanyProfile:      true,
						SharedTeamProfile:   true,
						ApplicantManagement: true,

						IncludePermanentSeats:        3,
						ExtraPermanentSeatPricePence: 299,
					},
				},
			)

			entitlements, err :=
				service.GetEntitlements(
					context.Background(),
					50,
				)

			if err != nil {
				t.Fatalf(
					"unexpected error: %v",
					err,
				)
			}

			if entitlements.IsActive {
				t.Fatal(
					"expected inactive subscription",
				)
			}

			if entitlements.IsTrial {
				t.Fatal(
					"expected non-trial subscription",
				)
			}

			if entitlements.CanApply {
				t.Fatal(
					"expected application access disabled",
				)
			}

			if entitlements.CanPostJob {
				t.Fatal(
					"expected posting access disabled",
				)
			}

			if entitlements.PostingIncluded ||
				entitlements.AnalyticsEnabled ||
				entitlements.TeamManagement ||
				entitlements.RecruitmentTools ||
				entitlements.DomesticOnly ||
				entitlements.JobPulseEnabled ||
				entitlements.RebookingEnabled ||
				entitlements.MyCleanersEnabled ||
				entitlements.CompanyProfile ||
				entitlements.SharedTeamProfile ||
				entitlements.ApplicantManagement {
				t.Fatal(
					"expected gated entitlements disabled",
				)
			}
		})
	}
}

func TestIsAllowedStatus(t *testing.T) {
	valid := []string{
		"trial",
		"active",
		"past_due",
		"cancelled",
		"expired",
	}

	for _, status := range valid {
		if !isAllowedStatus(status) {
			t.Fatalf(
				"expected %q to be valid",
				status,
			)
		}
	}

	invalid := []string{
		"",
		"banana",
		"pending",
		"deleted",
	}

	for _, status := range invalid {
		if isAllowedStatus(status) {
			t.Fatalf(
				"expected %q to be invalid",
				status,
			)
		}
	}
}

var _ Repository = (*MockRepository)(nil)
