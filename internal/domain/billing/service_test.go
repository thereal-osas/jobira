package billing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/payg"
	"github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"
)

type MockRepository struct {
	checkoutFamilyErr    error
	checkoutFamilyCalls  int
	checkoutFamilyUserID uint
	checkoutFamilyPlanID uint
	pricedRenewalCalled  bool
	pricedRenewalPlanID  uint
	pricedRenewalPriceID string

	plan            *BillingPlan
	email           string
	customerID      string
	promo           *PromoCode
	planErr         error
	emailErr        error
	customerErr     error
	upsertErr       error
	saveCheckoutErr error
	markCompleteErr error
	activateErr     error
	updateStatusErr error
	promoErr        error
	incrementErr    error

	customerAttemptErr     error
	customerClaimErr       error
	customerMarkCreatedErr error
	customerReconcileErr   error

	customerClaimCalls       int
	customerMarkCreatedCalls int
	customerReconcileCalls   int

	markCompleteCalled bool
	markCompleteResult bool
	markedSessionID    string
	markedCustomerID   string
	markedSubID        string

	activateCalled  bool
	activatedUserID uint
	activatedPlanID uint
	activatedSubID  string
	activatedStart  time.Time
	activatedEnd    time.Time

	replaceCalled  bool
	replacedUserID uint
	replacedPlanID uint
	replacedSubID  string
	replacedStart  time.Time
	replacedEnd    time.Time
	replaceErr     error

	updateStatusCalled    bool
	updatedCustomerID     string
	updatedStatus         string
	updatedSubscriptionID string

	updateCancellationCalled   bool
	cancellationCustomerID     string
	cancellationSubscriptionID string
	cancellationStatus         string
	cancellationAt             *time.Time
	updateCancellationErr      error
	customerCreationAttempt    *BillingCustomerCreationAttempt

	updateRenewalCalled   bool
	renewalCustomerID     string
	renewalSubscriptionID string
	renewalPeriodStart    time.Time
	renewalPeriodEnd      time.Time
	updateRenewalErr      error

	markExpiredCalled    bool
	markedExpiredSession string
	markExpiredErr       error

	reconcileVerifiedErr   error
	reconcileVerifiedCalls int

	checkoutSession             *CheckoutSessionRecord
	checkoutSessionErr          error
	getCheckoutSessionCalled    bool
	getCheckoutByCustomerCalled bool

	getPlanByPriceCalled bool
	requestedPriceID     string
	planByPrice          *BillingPlan
	planByPriceErr       error

	updatePlanCalled      bool
	updatedPlanCustomerID string
	updatedPlanSubID      string
	updatedPlanID         uint
	updatePlanErr         error

	reconcileCalled         bool
	reconcileCustomerID     string
	reconcileSubscriptionID string
	reconcileStatus         string
	reconcileCancelAt       *time.Time
	reconcilePlanID         uint
	reconcileErr            error

}

type MockStripeSubscriptionRetriever struct {
	subscription *stripe.Subscription
	err          error
	called       bool
}

func (m *MockRepository) ReconcileVerifiedStripeCustomer(
	ctx context.Context,
	userID uint,
	email string,
	stripeCustomerID string,
) error {
	m.reconcileVerifiedCalls++

	if m.reconcileVerifiedErr != nil {
		return m.reconcileVerifiedErr
	}

	attempt := m.customerCreationAttempt
	if attempt == nil || attempt.UserID != userID {
		return ErrCustomerConflict
	}

	switch attempt.Status {
	case "reconciliation_required", "created":
	case "creating":
		return ErrCustomerCreationInProgress
	default:
		return ErrCustomerConflict
	}

	if attempt.StripeCustomerID != nil &&
		*attempt.StripeCustomerID != stripeCustomerID {
		return ErrCustomerConflict
	}

	attempt.Status = "created"
	attempt.StripeCustomerID = &stripeCustomerID

	return nil
}

func (m *MockRepository) GetOrCreateCustomerCreationAttempt(
	ctx context.Context,
	userID uint,
	idempotencyKey string,
) (*BillingCustomerCreationAttempt, error) {
	if m.customerAttemptErr != nil {
		return nil, m.customerAttemptErr
	}

	if m.customerCreationAttempt == nil {
		m.customerCreationAttempt = &BillingCustomerCreationAttempt{
			UserID:         userID,
			IdempotencyKey: idempotencyKey,
			Status:         "pending",
		}
	}

	return m.customerCreationAttempt, nil
}

func (m *MockRepository) ClaimCustomerCreationAttempt(
	ctx context.Context,
	userID uint,
) (bool, error) {
	m.customerClaimCalls++

	if m.customerClaimErr != nil {
		return false, m.customerClaimErr
	}

	attempt := m.customerCreationAttempt
	if attempt == nil ||
		attempt.UserID != userID ||
		attempt.Status != "pending" {
		return false, nil
	}

	attempt.Status = "creating"
	return true, nil
}

func (m *MockRepository) MarkCustomerCreationAttemptCreated(
	ctx context.Context,
	userID uint,
	stripeCustomerID string,
) error {
	m.customerMarkCreatedCalls++

	if m.customerMarkCreatedErr != nil {
		return m.customerMarkCreatedErr
	}

	attempt := m.customerCreationAttempt
	if attempt == nil || attempt.UserID != userID {
		return ErrCustomerConflict
	}

	if attempt.StripeCustomerID != nil &&
		*attempt.StripeCustomerID != stripeCustomerID {
		return ErrCustomerConflict
	}

	if attempt.Status != "creating" &&
		attempt.Status != "created" &&
		attempt.Status != "reconciliation_required" {
		return ErrCustomerConflict
	}

	attempt.Status = "created"
	attempt.StripeCustomerID = &stripeCustomerID

	return nil
}

func (m *MockRepository) MarkCustomerCreationAttemptForReconciliation(
	ctx context.Context,
	userID uint,
) error {
	m.customerReconcileCalls++

	if m.customerReconcileErr != nil {
		return m.customerReconcileErr
	}

	attempt := m.customerCreationAttempt
	if attempt == nil ||
		attempt.UserID != userID ||
		(attempt.Status != "creating" &&
			attempt.Status != "reconciliation_required") ||
		attempt.StripeCustomerID != nil {
		return ErrCustomerConflict
	}

	attempt.Status = "reconciliation_required"
	return nil
}

func (m *MockRepository) MarkCheckoutSessionExpired(
	ctx context.Context,
	stripeSessionID string,
) error {
	m.markExpiredCalled = true
	m.markedExpiredSession = stripeSessionID

	return m.markExpiredErr
}

func (m *MockRepository) GetCheckoutSessionBySubscriptionID(
	ctx context.Context,
	stripeSubscriptionID string,
) (*CheckoutSessionRecord, error) {
	m.getCheckoutSessionCalled = true

	if m.checkoutSessionErr != nil {
		return nil, m.checkoutSessionErr
	}

	return m.checkoutSession, nil
}

func (m *MockRepository) GetCheckoutSessionByStripeSessionID(
	ctx context.Context,
	stripeSessionID string,
) (*CheckoutSessionRecord, error) {
	m.getCheckoutSessionCalled = true

	if m.checkoutSessionErr != nil {
		return nil, m.checkoutSessionErr
	}

	if m.checkoutSession != nil {
		return m.checkoutSession, nil
	}

	return &CheckoutSessionRecord{
		UserID:               5,
		PlanID:               2,
		StripeSessionID:      stripeSessionID,
		StripeCustomerID:     "cus_123",
		StripeSubscriptionID: "sub_123",
		Status:               "pending",
	}, nil
}

func (m *MockRepository) GetCheckoutSessionByCustomerID(
	ctx context.Context,
	stripeCustomerID string,
) (*CheckoutSessionRecord, error) {
	m.getCheckoutByCustomerCalled = true

	if m.checkoutSessionErr != nil {
		return nil, m.checkoutSessionErr
	}

	return m.checkoutSession, nil
}

func (m *MockStripeSubscriptionRetriever) Get(
	subscriptionID string,
) (*stripe.Subscription, error) {
	m.called = true

	if m.err != nil {
		return nil, m.err
	}

	return m.subscription, nil
}

func (m *MockRepository) GetPlanByID(
	ctx context.Context,
	planID uint,
) (*BillingPlan, error) {
	if m.planErr != nil {
		return nil, m.planErr
	}
	return m.plan, nil
}

func (m *MockRepository) GetPlanByStripePriceID(
	ctx context.Context,
	stripePriceID string,
) (*BillingPlan, error) {
	m.getPlanByPriceCalled = true
	m.requestedPriceID = stripePriceID

	if m.planByPriceErr != nil {
		return nil, m.planByPriceErr
	}

	return m.planByPrice, nil
}

func (m *MockRepository) UpdateUserSubscriptionPlanByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	planID uint,
) error {
	m.updatePlanCalled = true
	m.updatedPlanCustomerID = stripeCustomerID
	m.updatedPlanSubID = stripeSubscriptionID
	m.updatedPlanID = planID

	return m.updatePlanErr
}

func (m *MockRepository) ReconcileUserSubscriptionByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
	cancelAt *time.Time,
	planID uint,
) error {
	m.reconcileCalled = true
	m.reconcileCustomerID = stripeCustomerID
	m.reconcileSubscriptionID = stripeSubscriptionID
	m.reconcileStatus = status
	m.reconcileCancelAt = cancelAt
	m.reconcilePlanID = planID

	return m.reconcileErr
}

func (m *MockRepository) GetUserEmail(
	ctx context.Context,
	userID uint,
) (string, error) {
	if m.emailErr != nil {
		return "", m.emailErr
	}
	return m.email, nil
}

func (m *MockRepository) GetStripeCustomerID(
	ctx context.Context,
	userID uint,
) (string, error) {
	if m.customerErr != nil {
		return "", m.customerErr
	}
	return m.customerID, nil
}

func (m *MockRepository) UpsertBillingCustomer(
	ctx context.Context,
	userID uint,
	email string,
	stripeCustomerID string,
) error {
	return m.upsertErr
}

func (m *MockRepository) SaveCheckoutSession(
	ctx context.Context,
	record *CheckoutSessionRecord,
) error {
	return m.saveCheckoutErr
}

func (m *MockRepository) MarkCheckoutSessionComplete(
	ctx context.Context,
	stripeSessionID string,
	stripeCustomerID string,
	stripeSubscriptionID string,
) (bool, error) {
	m.markCompleteCalled = true
	m.markedSessionID = stripeSessionID
	m.markedCustomerID = stripeCustomerID
	m.markedSubID = stripeSubscriptionID

	if m.markCompleteErr != nil {
		return false, m.markCompleteErr
	}

	return m.markCompleteResult, nil
}

func (m *MockRepository) ActivateUserSubscription(
	ctx context.Context,
	userID uint,
	planID uint,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	m.activateCalled = true
	m.activatedUserID = userID
	m.activatedPlanID = planID
	m.activatedSubID = stripeSubscriptionID
	m.activatedStart = periodStart
	m.activatedEnd = periodEnd

	return m.activateErr
}

func (m *MockRepository) ReplaceUserSubscriptionFromCheckout(
	ctx context.Context,
	userID uint,
	planID uint,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	m.replaceCalled = true
	m.replacedUserID = userID
	m.replacedPlanID = planID
	m.replacedSubID = stripeSubscriptionID
	m.replacedStart = periodStart
	m.replacedEnd = periodEnd

	return m.replaceErr
}

func (m *MockRepository) UpdateUserSubscriptionStatusByCustomer(
	ctx context.Context,
	stripeCustomerID string,
	status string,
) error {
	m.updateStatusCalled = true
	m.updatedCustomerID = stripeCustomerID
	m.updatedStatus = status

	return m.updateStatusErr
}

func (m *MockRepository) UpdateUserSubscriptionRenewalByCustomer(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	m.updateRenewalCalled = true
	m.renewalCustomerID = stripeCustomerID
	m.renewalSubscriptionID = stripeSubscriptionID
	m.renewalPeriodStart = periodStart
	m.renewalPeriodEnd = periodEnd

	return m.updateRenewalErr
}

func (m *MockRepository) GetPromoCode(
	ctx context.Context,
	code string,
) (*PromoCode, error) {
	if m.promoErr != nil {
		return nil, m.promoErr
	}
	return m.promo, nil
}

func (m *MockRepository) IncrementPromoUse(
	ctx context.Context,
	code string,
) error {
	return m.incrementErr
}



type mockPaygRepository struct {
	payment *payg.PostingPayment

	getByCheckoutSessionIDFunc func(
		ctx context.Context,
		sessionID string,
	) (*payg.PostingPayment, error)

	setStripePaymentIntentFunc func(
		ctx context.Context,
		paymentID uint,
		paymentIntentID string,
	) error

	updateStatusFunc func(
		ctx context.Context,
		paymentID uint,
		status string,
	) error
}

func (m *mockPaygRepository) Create(
	ctx context.Context,
	payment *payg.PostingPayment,
) error {
	return nil
}

func (m *mockPaygRepository) GetByID(
	ctx context.Context,
	id uint,
) (*payg.PostingPayment, error) {
	return m.payment, nil
}

func (m *mockPaygRepository) GetByJobID(
	ctx context.Context,
	jobID uint,
) (*payg.PostingPayment, error) {
	return m.payment, nil
}

func (m *mockPaygRepository) GetByCheckoutSessionID(
	ctx context.Context,
	sessionID string,
) (*payg.PostingPayment, error) {
	if m.getByCheckoutSessionIDFunc != nil {
		return m.getByCheckoutSessionIDFunc(ctx, sessionID)
	}

	return m.payment, nil
}

func (m *mockPaygRepository) SetStripeCheckoutSession(
	ctx context.Context,
	paymentID uint,
	sessionID string,
) error {
	return nil
}

func (m *mockPaygRepository) SetStripePaymentIntent(
	ctx context.Context,
	paymentID uint,
	paymentIntentID string,
) error {
	if m.setStripePaymentIntentFunc != nil {
		return m.setStripePaymentIntentFunc(
			ctx,
			paymentID,
			paymentIntentID,
		)
	}

	return nil
}

func (m *MockRepository) UpdateUserSubscriptionStatusByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
) error {
	m.updatedSubscriptionID = stripeSubscriptionID

	return m.UpdateUserSubscriptionStatusByCustomer(
		ctx,
		stripeCustomerID,
		status,
	)
}

func (m *MockRepository) UpdateUserSubscriptionRenewalByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
) error {
	return m.UpdateUserSubscriptionRenewalByCustomer(
		ctx,
		stripeCustomerID,
		stripeSubscriptionID,
		periodStart,
		periodEnd,
	)
}

func (m *mockPaygRepository) UpdateStatus(
	ctx context.Context,
	paymentID uint,
	status string,
) error {
	if m.updateStatusFunc != nil {
		return m.updateStatusFunc(ctx, paymentID, status)
	}

	return nil
}

type mockJobsRepository struct {
	job        *jobs.Job
	updatedJob *jobs.Job

	getByIDFunc func(
		ctx context.Context,
		id uint,
	) (*jobs.Job, error)

	updateFunc func(
		ctx context.Context,
		job *jobs.Job,
	) error
}

func (m *mockJobsRepository) Create(
	ctx context.Context,
	job *jobs.Job,
) error {
	return nil
}

func (m *mockJobsRepository) GetByID(
	ctx context.Context,
	id uint,
) (*jobs.Job, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}

	return m.job, nil
}

func (m *mockJobsRepository) List(
	ctx context.Context,
	page jobs.Page,
) ([]jobs.Job, error) {
	return nil, nil
}

func (m *mockJobsRepository) ListByClientID(
	ctx context.Context,
	clientID uint,
) ([]jobs.Job, error) {
	return nil, nil
}

func (m *mockJobsRepository) ListForAdmin(
	ctx context.Context,
	filters jobs.AdminJobFilters,
) ([]jobs.Job, int, error) {
	return nil, 0, nil
}

func (m *mockJobsRepository) Update(
	ctx context.Context,
	job *jobs.Job,
) error {
	m.updatedJob = job

	if m.updateFunc != nil {
		return m.updateFunc(ctx, job)
	}

	return nil
}

func (m *mockJobsRepository) Delete(
	ctx context.Context,
	id uint,
) error {
	return nil
}

func (m *mockJobsRepository) Search(
	ctx context.Context,
	req jobs.SearchJobRequest,
) ([]jobs.Job, error) {
	return nil, nil
}

func (m *MockRepository) UpdateUserSubscriptionCancellationByStripeIDs(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	status string,
	cancelAt *time.Time,
) error {
	m.updateCancellationCalled = true
	m.cancellationCustomerID = stripeCustomerID
	m.cancellationSubscriptionID = stripeSubscriptionID
	m.cancellationStatus = status
	m.cancellationAt = cancelAt

	return m.updateCancellationErr
}

func TestNewService(t *testing.T) {
	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{},
		nil,
		nil,
	)

	if service == nil {
		t.Fatal("expected service")
	}

	if service.repo != repo {
		t.Fatal("expected repository assigned")
	}
}

func TestCreateCheckoutSession_InvalidInput(t *testing.T) {
	service := NewService(
		&MockRepository{},
		StripeConfig{},
		nil,
		nil,
	)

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
			result, err := service.CreateCheckoutSession(
				context.Background(),
				test.userID,
				CreateCheckoutSessionRequest{
					PlanID: test.planID,
				},
			)

			if result != nil {
				t.Fatal("expected nil response")
			}

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestCreateCheckoutSession_MissingConfig(t *testing.T) {
	service := NewService(
		&MockRepository{},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if !errors.Is(
		err,
		ErrCheckoutSessionError,
	) {
		t.Fatalf(
			"expected checkout config error got %v",
			err,
		)
	}
}

func checkoutConfig() StripeConfig {
	return StripeConfig{
		SecretKey:  "sk_test_fake",
		SuccessURL: "https://example.com/success",
		CancelURL:  "https://example.com/cancel",
	}
}

func testStripeSubscription(
	periodStart time.Time,
	periodEnd time.Time,
) *stripe.Subscription {
	return &stripe.Subscription{
		ID:       "sub_123",
		Customer: &stripe.Customer{ID: "cus_123"},
		Status:   stripe.SubscriptionStatusActive,
		Items: &stripe.SubscriptionItemList{
			Data: []*stripe.SubscriptionItem{
				{
					ID:                 "si_123",
					CurrentPeriodStart: periodStart.Unix(),
					CurrentPeriodEnd:   periodEnd.Unix(),
				},
			},
		},
	}
}

func signedStripeWebhook(
	payload []byte,
	secret string,
) *webhook.SignedPayload {
	return webhook.GenerateTestSignedPayload(
		&webhook.UnsignedPayload{
			Payload: payload,
			Secret:  secret,
		},
	)
}

func stripeEventPayload(
	eventType string,
	objectJSON string,
) []byte {
	return []byte(
		`{
			"id":"evt_test",
			"object":"event",
			"api_version":"` + stripe.APIVersion + `",
			"type":"` + eventType + `",
			"data":{
				"object":` + objectJSON + `
			}
		}`,
	)
}

func TestCreateCheckoutSession_PlanNotFound(t *testing.T) {
	service := NewService(
		&MockRepository{
			planErr: ErrPlanNotFound,
		},
		checkoutConfig(),
		nil,
		nil,
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		CreateCheckoutSessionRequest{
			PlanID: 99,
		},
	)

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf(
			"expected ErrPlanNotFound got %v",
			err,
		)
	}
}

func TestCreateCheckoutSession_PlanLookupError(
	t *testing.T,
) {
	lookupErr := errors.New("plan lookup failed")

	service := NewService(
		&MockRepository{
			planErr: lookupErr,
		},
		checkoutConfig(),
		nil,
		nil,
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if !errors.Is(err, lookupErr) {
		t.Fatalf(
			"expected lookup error got %v",
			err,
		)
	}
}

func TestCreateCheckoutSession_MissingStripePrice(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{
			plan: &BillingPlan{
				ID:            1,
				StripePriceID: "   ",
			},
		},
		checkoutConfig(),
		nil,
		nil,
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if !errors.Is(err, ErrStripePriceMissing) {
		t.Fatalf(
			"expected ErrStripePriceMissing got %v",
			err,
		)
	}
}

func TestCreateCheckoutSession_EmailLookupError(
	t *testing.T,
) {
	emailErr := errors.New("email lookup failed")

	service := NewService(
		&MockRepository{
			plan: &BillingPlan{
				ID:            1,
				StripePriceID: "price_test",
			},
			emailErr: emailErr,
		},
		checkoutConfig(),
		nil,
		nil,
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if !errors.Is(err, emailErr) {
		t.Fatalf(
			"expected email error got %v",
			err,
		)
	}
}

func TestCreateCheckoutSession_CustomerLookupError(
	t *testing.T,
) {
	customerErr := errors.New(
		"customer lookup failed",
	)

	service := NewService(
		&MockRepository{
			plan: &BillingPlan{
				ID:            1,
				StripePriceID: "price_test",
			},
			email:       "test@example.com",
			customerErr: customerErr,
		},
		checkoutConfig(),
		nil,
		nil,
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if !errors.Is(err, customerErr) {
		t.Fatalf(
			"expected customer error got %v",
			err,
		)
	}
}

func TestCreateCheckoutSession_CustomerNotFound(
	t *testing.T,
) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            1,
			StripePriceID: "price_test",
		},
		email:       "test@example.com",
		customerErr: ErrCustomerNotFound,
	}

	if repo.customerErr != ErrCustomerNotFound {
		t.Fatal("expected customer not found error")
	}

	customerID, err := repo.GetStripeCustomerID(
		context.Background(),
		5,
	)

	if customerID != "" {
		t.Fatalf(
			"expected empty customer ID, got %q",
			customerID,
		)
	}

	if !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf(
			"expected ErrCustomerNotFound, got %v",
			err,
		)
	}
}

func TestCreateBillingPortalSession_InvalidUser(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{},
		StripeConfig{},
		nil,
		nil,
	)

	result, err := service.CreateBillingPortalSession(
		context.Background(),
		0,
	)

	if result != nil {
		t.Fatal("expected nil response")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestCreateBillingPortalSession_MissingConfig(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.CreateBillingPortalSession(
		context.Background(),
		1,
	)

	if !errors.Is(err, ErrPortalSessionError) {
		t.Fatalf(
			"expected ErrPortalSessionError got %v",
			err,
		)
	}
}

func TestCreateBillingPortalSession_CustomerNotFound(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{
			customerErr: ErrCustomerNotFound,
		},
		StripeConfig{
			SecretKey:       "sk_test_fake",
			PortalReturnURL: "https://example.com/account",
		},
		nil,
		nil,
	)

	_, err := service.CreateBillingPortalSession(
		context.Background(),
		1,
	)

	if !errors.Is(err, ErrCustomerNotFound) {
		t.Fatalf(
			"expected ErrCustomerNotFound got %v",
			err,
		)
	}
}

func TestCreateBillingPortalSession_CustomerLookupError(
	t *testing.T,
) {
	lookupErr := errors.New("lookup failed")

	service := NewService(
		&MockRepository{
			customerErr: lookupErr,
		},
		StripeConfig{
			SecretKey:       "sk_test_fake",
			PortalReturnURL: "https://example.com/account",
		},
		nil,
		nil,
	)

	_, err := service.CreateBillingPortalSession(
		context.Background(),
		1,
	)

	if !errors.Is(err, lookupErr) {
		t.Fatalf(
			"expected lookup error got %v",
			err,
		)
	}
}

func TestHandleWebhook_MissingSecret(t *testing.T) {
	service := NewService(
		&MockRepository{},
		StripeConfig{},
		nil,
		nil,
	)

	err := service.HandleWebhook(
		context.Background(),
		[]byte(`{}`),
		"",
	)

	if !errors.Is(err, ErrWebhookInvalid) {
		t.Fatalf(
			"expected ErrWebhookInvalid got %v",
			err,
		)
	}
}

func TestHandleWebhook_InvalidSignature(t *testing.T) {
	service := NewService(
		&MockRepository{},
		StripeConfig{
			WebhookSecret: "whsec_fake",
		},
		nil,
		nil,
	)

	err := service.HandleWebhook(
		context.Background(),
		[]byte(`{"type":"test"}`),
		"invalid-signature",
	)

	if !errors.Is(err, ErrWebhookInvalid) {
		t.Fatalf(
			"expected ErrWebhookInvalid got %v",
			err,
		)
	}
}

func TestHandleWebhook_CheckoutCompleted_Success(
	t *testing.T,
) {

	periodStart := time.Date(
		2026,
		time.September,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := time.Date(
		2026,
		time.October,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	const secret = "whsec_test_secret"

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},

		markCompleteResult: true,
	}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			periodStart,
			periodEnd,
		),
	}

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
		"id":"cs_123",
		"object":"checkout.session",
		"customer":"cus_123",
		"subscription":"sub_123",
		"metadata":{
			"user_id":"5",
			"plan_id":"2"
		}
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if !repo.markCompleteCalled {
		t.Fatal(
			"expected checkout session to be marked complete",
		)
	}

	if repo.markedSessionID != "cs_123" {
		t.Fatalf(
			"expected session cs_123 got %q",
			repo.markedSessionID,
		)
	}

	if repo.markedCustomerID != "cus_123" {
		t.Fatalf(
			"expected customer cus_123 got %q",
			repo.markedCustomerID,
		)
	}

	if repo.markedSubID != "sub_123" {
		t.Fatalf(
			"expected subscription sub_123 got %q",
			repo.markedSubID,
		)
	}

	if !repo.replaceCalled {
		t.Fatal("expected subscription replacement")
	}

	if repo.replacedUserID != 5 {
		t.Fatalf(
			"expected user 5 got %d",
			repo.replacedUserID,
		)
	}

	if repo.replacedPlanID != 2 {
		t.Fatalf(
			"expected plan 2 got %d",
			repo.replacedPlanID,
		)
	}

	if repo.replacedSubID != "sub_123" {
		t.Fatalf(
			"expected subscription sub_123 got %q",
			repo.replacedSubID,
		)
	}

	if !repo.replacedStart.Equal(periodStart) {
		t.Fatalf(
			"expected period start %v got %v",
			periodStart,
			repo.replacedStart,
		)
	}

	if !repo.replacedEnd.Equal(periodEnd) {
		t.Fatalf(
			"expected period end %v got %v",
			periodEnd,
			repo.replacedEnd,
		)
	}
}

func TestHandleWebhook_CheckoutCompleted_MissingMetadata(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
		"id":"cs_123",
		"object":"checkout.session",
		"customer":"cus_123",
		"subscription":"sub_123",
		"metadata":{}
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}

	if repo.markCompleteCalled {
		t.Fatal(
			"checkout should not be marked complete",
		)
	}

	if repo.activateCalled {
		t.Fatal(
			"subscription should not be activated",
		)
	}
}

func TestHandleWebhook_CheckoutCompleted_MissingStripeIDs(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
		"id":"cs_123",
		"object":"checkout.session",
		"metadata":{
			"user_id":"5",
			"plan_id":"2"
		}
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)

	if !errors.Is(err, ErrWebhookInvalid) {
		t.Fatalf(
			"expected ErrWebhookInvalid got %v",
			err,
		)
	}

	if repo.markCompleteCalled {
		t.Fatal(
			"checkout should not be marked complete",
		)
	}

	if repo.activateCalled {
		t.Fatal(
			"subscription should not be activated",
		)
	}
}

func TestHandleWebhook_CheckoutCompleted_MarkCompleteError(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	expectedErr := errors.New(
		"mark checkout failed",
	)

	repo := &MockRepository{
		markCompleteErr: expectedErr,
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},
	}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	periodStart := time.Date(
		2026, time.October, 11, 12, 0, 0, 0, time.UTC,
	)
	periodEnd := periodStart.AddDate(0, 1, 0)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(periodStart, periodEnd),
	}

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
		"id":"cs_123",
		"object":"checkout.session",
		"customer":"cus_123",
		"subscription":"sub_123",
		"metadata":{
			"user_id":"5",
			"plan_id":"2"
		}
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected mark error got %v",
			err,
		)
	}

	if !repo.markCompleteCalled {
		t.Fatal(
			"expected mark complete attempt",
		)
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal(
			"activation should not run after mark failure",
		)
	}
}

func TestHandleWebhook_CheckoutCompleted_ActivationError(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	expectedErr := errors.New(
		"activation failed",
	)

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},

		replaceErr:         expectedErr,
		markCompleteResult: true,
	}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			time.Date(
				2026,
				time.September,
				2,
				12,
				0,
				0,
				0,
				time.UTC,
			),
			time.Date(
				2026,
				time.October,
				2,
				12,
				0,
				0,
				0,
				time.UTC,
			),
		),
	}

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
		"id":"cs_123",
		"object":"checkout.session",
		"customer":"cus_123",
		"subscription":"sub_123",
		"metadata":{
			"user_id":"5",
			"plan_id":"2"
		}
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected replacement error got %v",
			err,
		)
	}

	if !repo.markCompleteCalled {
		t.Fatal(
			"expected checkout marked complete",
		)
	}

	if !repo.replaceCalled {
		t.Fatal(
			"expected subscription replacement",
		)
	}
}

func TestHandleWebhook_CheckoutCompleted_IdentityMismatch(t *testing.T) {
	tests := []struct {
		name   string
		record *CheckoutSessionRecord
	}{
		{
			name: "wrong user",
			record: &CheckoutSessionRecord{
				UserID:               99,
				PlanID:               2,
				StripeSessionID:      "cs_123",
				StripeCustomerID:     "cus_123",
				StripeSubscriptionID: "sub_123",
			},
		},
		{
			name: "wrong plan",
			record: &CheckoutSessionRecord{
				UserID:               5,
				PlanID:               99,
				StripeSessionID:      "cs_123",
				StripeCustomerID:     "cus_123",
				StripeSubscriptionID: "sub_123",
			},
		},
		{
			name: "wrong customer",
			record: &CheckoutSessionRecord{
				UserID:               5,
				PlanID:               2,
				StripeSessionID:      "cs_123",
				StripeCustomerID:     "cus_other",
				StripeSubscriptionID: "sub_123",
			},
		},
		{
			name: "wrong subscription",
			record: &CheckoutSessionRecord{
				UserID:               5,
				PlanID:               2,
				StripeSessionID:      "cs_123",
				StripeCustomerID:     "cus_123",
				StripeSubscriptionID: "sub_other",
			},
		},
		{
			name: "wrong session",
			record: &CheckoutSessionRecord{
				UserID:               5,
				PlanID:               2,
				StripeSessionID:      "cs_other",
				StripeCustomerID:     "cus_123",
				StripeSubscriptionID: "sub_123",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &MockRepository{
				checkoutSession: tt.record,
			}

			cfg := checkoutConfig()
			cfg.WebhookSecret = "whsec_test"

			service := NewService(repo, cfg, nil, nil)

			payload := stripeEventPayload(
				"checkout.session.completed",
				`{
					"id":"cs_123",
					"object":"checkout.session",
					"customer":"cus_123",
					"subscription":"sub_123",
					"metadata":{
						"user_id":"5",
						"plan_id":"2"
					}
				}`,
			)

			err := service.HandleWebhook(
				context.Background(),
				payload,
				signedStripeWebhook(
					payload,
					cfg.WebhookSecret,
				).Header,
			)

			if !errors.Is(err, ErrWebhookInvalid) {
				t.Fatalf(
					"expected ErrWebhookInvalid, got %v",
					err,
				)
			}

			if repo.markCompleteCalled {
				t.Fatal("mismatched checkout must not be completed")
			}

			if repo.activateCalled {
				t.Fatal("mismatched checkout must not activate subscription")
			}
		})
	}
}

func TestHandleWebhook_CheckoutCompleted_UnknownSession(t *testing.T) {
	repo := &MockRepository{
		checkoutSessionErr: ErrCheckoutSessionNotFound,
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
			"id":"cs_123",
			"object":"checkout.session",
			"customer":"cus_123",
			"subscription":"sub_123",
			"metadata":{
				"user_id":"5",
				"plan_id":"2"
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if !errors.Is(err, ErrCheckoutSessionNotFound) {
		t.Fatalf(
			"expected ErrCheckoutSessionNotFound, got %v",
			err,
		)
	}

	if repo.markCompleteCalled || repo.activateCalled {
		t.Fatal("unknown checkout must not complete or activate")
	}
}

func TestHandleWebhook_SubscriptionDeleted_Success(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusCanceled,
		},
	}

	payload := stripeEventPayload(
		"customer.subscription.deleted",
		`{
			"id":"sub_123",
			"object":"subscription",
			"customer":"cus_123",
			"status":"canceled"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.updateStatusCalled {
		t.Fatal("expected cancellation status update")
	}

	if repo.updatedCustomerID != "cus_123" {
		t.Fatalf("unexpected customer ID: %s", repo.updatedCustomerID)
	}

	if repo.updatedSubscriptionID != "sub_123" {
		t.Fatalf("unexpected subscription ID: %s", repo.updatedSubscriptionID)
	}

	if repo.updatedStatus != "cancelled" {
		t.Fatalf("expected cancelled, got %s", repo.updatedStatus)
	}
}

func TestHandleWebhook_SubscriptionDeleted_StaleEventIgnored(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusActive,
		},
	}

	payload := stripeEventPayload(
		"customer.subscription.deleted",
		`{
			"id":"sub_123",
			"object":"subscription",
			"customer":"cus_123",
			"status":"canceled"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.updateStatusCalled {
		t.Fatal("stale cancellation must not change subscription status")
	}
}

func TestHandleWebhook_InvoicePaid_CancelledSubscriptionIgnored(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{
		planByPrice: &BillingPlan{ID: 2, StripePriceID: activationFixturePriceID}}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusCanceled,
		},
	}

	payload := stripeEventPayload(
		"invoice.paid",
		`{
			"id":"in_old_paid",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.updateRenewalCalled {
		t.Fatal("cancelled subscription must not be renewed")
	}

	if repo.activateCalled {
		t.Fatal("cancelled subscription must not be reactivated")
	}
}

func TestHandleWebhook_SubscriptionUpdated_Success(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{
		planByPrice: &BillingPlan{
			ID:            3,
			Name:          "Solo Monthly",
			StripePriceID: "price_solo_monthly",
		},
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusPastDue,
			Items: &stripe.SubscriptionItemList{
				Data: []*stripe.SubscriptionItem{
					{
						Quantity: 1,
						Price: &stripe.Price{
							ID: "price_solo_monthly",
						},
					},
				},
			},
		},
	}

	payload := stripeEventPayload(
		"customer.subscription.updated",
		`{
			"id":"sub_123",
			"object":"subscription",
			"customer":"cus_123",
			"status":"past_due"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.reconcileCalled {
		t.Fatal("expected atomic subscription reconciliation")
	}
	if repo.reconcileCustomerID != "cus_123" {
		t.Fatalf("expected cus_123, got %q", repo.reconcileCustomerID)
	}

	if repo.reconcileSubscriptionID != "sub_123" {
		t.Fatalf("expected sub_123, got %q", repo.reconcileSubscriptionID)
	}

	if repo.reconcileStatus != "past_due" {
		t.Fatalf("expected past_due, got %q", repo.reconcileStatus)
	}

	if repo.reconcileCancelAt != nil {
		t.Fatal("expected no cancellation date")
	}

	if !repo.getPlanByPriceCalled {
		t.Fatal("expected Stripe price lookup")
	}

	if repo.requestedPriceID != "price_solo_monthly" {
		t.Fatalf(
			"expected price_solo_monthly, got %q",
			repo.requestedPriceID,
		)
	}

	if !repo.reconcileCalled {
		t.Fatal("expected atomic plan update")
	}

	if repo.reconcilePlanID != 3 {
		t.Fatalf("expected plan ID 3, got %d", repo.reconcilePlanID)
	}

	if repo.reconcileCustomerID != "cus_123" ||
		repo.reconcileSubscriptionID != "sub_123" {
		t.Fatal("subscription plan updated for incorrect Stripe IDs")
	}
}

func TestHandleWebhook_SubscriptionUpdated_UsesCurrentStripeStatus(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{
		planByPrice: &BillingPlan{
			ID:            5,
			Name:          "Premium Monthly",
			StripePriceID: "price_premium_monthly",
		},
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusActive,
			Items: &stripe.SubscriptionItemList{
				Data: []*stripe.SubscriptionItem{
					{
						Quantity: 1,
						Price: &stripe.Price{
							ID: "price_premium_monthly",
						},
					},
				},
			},
		},
	}

	payload := stripeEventPayload(
		"customer.subscription.updated",
		`{
			"id":"sub_123",
			"object":"subscription",
			"customer":"cus_123",
			"status":"past_due"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.reconcileCalled {
		t.Fatal("expected status reconciliation")
	}

	if repo.reconcileStatus != "active" {
		t.Fatalf(
			"expected current Stripe status active, got %q",
			repo.cancellationStatus,
		)
	}

	if repo.reconcileCancelAt != nil {
		t.Fatal("expected no cancellation date")
	}

	if !repo.reconcileCalled {
		t.Fatal("expected subscription plan reconciliation")
	}

	if repo.reconcilePlanID != 5 {
		t.Fatalf(
			"expected Premium plan ID 5, got %d",
			repo.reconcilePlanID,
		)
	}

	if repo.requestedPriceID != "price_premium_monthly" {
		t.Fatalf(
			"expected current Stripe price, got %q",
			repo.requestedPriceID,
		)
	}
}

func TestHandleWebhook_SubscriptionWithoutCustomer_NoOp(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"customer.subscription.deleted",
		`{
		"id":"sub_123",
		"object":"subscription",
		"status":"canceled"
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if repo.updateStatusCalled {
		t.Fatal(
			"status update should not run without customer",
		)
	}
}

func TestHandleWebhook_UnknownEvent_NoOp(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"payment_intent.created",
		`{
		"id":"pi_123",
		"object":"payment_intent"
	}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if repo.markCompleteCalled {
		t.Fatal(
			"checkout operation should not run",
		)
	}

	if repo.activateCalled {
		t.Fatal(
			"activation should not run",
		)
	}

	if repo.updateStatusCalled {
		t.Fatal(
			"status update should not run",
		)
	}
}

func TestMetadataUint_Success(t *testing.T) {
	result, err := metadataUint(
		map[string]string{
			"user_id": "42",
		},
		"user_id",
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result != 42 {
		t.Fatalf(
			"expected 42 got %d",
			result,
		)
	}
}

func TestMetadataUint_Missing(t *testing.T) {
	_, err := metadataUint(
		map[string]string{},
		"user_id",
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput got %v",
			err,
		)
	}
}

func TestMetadataUint_InvalidNumber(t *testing.T) {
	_, err := metadataUint(
		map[string]string{
			"user_id": "abc",
		},
		"user_id",
	)

	if err == nil {
		t.Fatal("expected parse error")
	}
}

func TestValidatePromoCode_InvalidInput(t *testing.T) {
	service := NewService(
		&MockRepository{},
		StripeConfig{},
		nil,
		nil,
	)

	tests := []struct {
		name   string
		userID uint
		code   string
	}{
		{
			name:   "zero user",
			userID: 0,
			code:   "SAVE10",
		},
		{
			name:   "empty code",
			userID: 1,
			code:   "",
		},
		{
			name:   "whitespace code",
			userID: 1,
			code:   "   ",
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := service.ValidatePromoCode(
				context.Background(),
				test.userID,
				ValidatePromoCodeRequest{
					Code: test.code,
				},
			)

			if result != nil {
				t.Fatal("expected nil response")
			}

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(
					"expected ErrInvalidInput got %v",
					err,
				)
			}
		})
	}
}

func TestValidatePromoCode_NotFound(t *testing.T) {
	service := NewService(
		&MockRepository{
			promoErr: ErrPromoCodeNotFound,
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code: "NOPE",
		},
	)

	if !errors.Is(err, ErrPromoCodeNotFound) {
		t.Fatalf(
			"expected ErrPromoCodeNotFound got %v",
			err,
		)
	}
}

func TestValidatePromoCode_RepositoryError(
	t *testing.T,
) {
	repositoryErr := errors.New("database failed")

	service := NewService(
		&MockRepository{
			promoErr: repositoryErr,
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code: "SAVE10",
		},
	)

	if !errors.Is(err, repositoryErr) {
		t.Fatalf(
			"expected repository error got %v",
			err,
		)
	}
}

func TestValidatePromoCode_Inactive(t *testing.T) {
	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:     "SAVE10",
				IsActive: false,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code: "SAVE10",
		},
	)

	if !errors.Is(err, ErrPromoCodeInvalid) {
		t.Fatalf(
			"expected invalid promo got %v",
			err,
		)
	}
}

func TestValidatePromoCode_NotStarted(t *testing.T) {
	startsAt := time.Now().Add(time.Hour)

	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:     "FUTURE",
				IsActive: true,
				StartsAt: &startsAt,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code: "FUTURE",
		},
	)

	if !errors.Is(err, ErrPromoCodeInvalid) {
		t.Fatalf(
			"expected invalid promo got %v",
			err,
		)
	}
}

func TestValidatePromoCode_Expired(t *testing.T) {
	expiresAt := time.Now().Add(-time.Hour)

	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:      "OLD",
				IsActive:  true,
				ExpiresAt: &expiresAt,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code: "OLD",
		},
	)

	if !errors.Is(err, ErrPromoCodeInvalid) {
		t.Fatalf(
			"expected invalid promo got %v",
			err,
		)
	}
}

func TestValidatePromoCode_MaxUsesReached(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:      "FULL",
				IsActive:  true,
				MaxUses:   10,
				TimesUsed: 10,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code: "FULL",
		},
	)

	if !errors.Is(err, ErrPromoCodeInvalid) {
		t.Fatalf(
			"expected invalid promo got %v",
			err,
		)
	}
}

func TestValidatePromoCode_WrongPlan(t *testing.T) {
	planID := uint(2)

	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:     "PLAN2",
				IsActive: true,
				PlanID:   &planID,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	_, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code:   "PLAN2",
			PlanID: 3,
		},
	)

	if !errors.Is(err, ErrPromoCodeInvalid) {
		t.Fatalf(
			"expected invalid promo got %v",
			err,
		)
	}
}

func TestValidatePromoCode_Success(t *testing.T) {
	planID := uint(2)

	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:             "SAVE20",
				Description:      "20 percent off",
				DiscountType:     "percentage",
				PercentageOff:    20,
				FixedAmountPence: 0,
				FreeMonths:       0,
				IsActive:         true,
				PlanID:           &planID,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	result, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code:   "  SAVE20  ",
			PlanID: 2,
		},
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result == nil {
		t.Fatal("expected response")
	}

	if !result.Valid {
		t.Fatal("expected valid promo")
	}

	if result.Code != "SAVE20" {
		t.Fatalf(
			"expected SAVE20 got %q",
			result.Code,
		)
	}

	if result.PercentageOff != 20 {
		t.Fatalf(
			"expected 20 got %d",
			result.PercentageOff,
		)
	}
}

func TestValidatePromoCode_GenericPromoAllowsAnyPlan(
	t *testing.T,
) {
	service := NewService(
		&MockRepository{
			promo: &PromoCode{
				Code:     "ANYPLAN",
				IsActive: true,
				PlanID:   nil,
			},
		},
		StripeConfig{},
		nil,
		nil,
	)

	result, err := service.ValidatePromoCode(
		context.Background(),
		1,
		ValidatePromoCodeRequest{
			Code:   "ANYPLAN",
			PlanID: 999,
		},
	)

	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if result == nil || !result.Valid {
		t.Fatal("expected valid promo")
	}
}

func TestHandleWebhook_CheckoutCompleted_Duplicate_RetriesActivation(t *testing.T) {
	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},

		markCompleteResult: false,
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	periodStart := time.Date(
		2026,
		time.September,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := time.Date(
		2026,
		time.October,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			periodStart,
			periodEnd,
		),
	}

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
			"id":"cs_123",
			"object":"checkout.session",
			"customer":"cus_123",
			"subscription":"sub_123",
			"metadata":{
				"user_id":"5",
				"plan_id":"2"
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.markCompleteCalled {
		t.Fatal("expected checkout completion check")
	}

	if !repo.replaceCalled {
		t.Fatal("duplicate webhook must replace subscription")
	}
}

func TestHandleWebhook_InvoicePaid_Success(t *testing.T) {
	periodStart := time.Date(
		2026,
		time.September,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := time.Date(
		2026,
		time.October,
		2,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	repo := &MockRepository{
		planByPrice: &BillingPlan{ID: 2, StripePriceID: activationFixturePriceID}}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	retriever := &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			periodStart,
			periodEnd,
		),
	}

	service.subscriptionRetriever = retriever

	payload := stripeEventPayload(
		"invoice.paid",
		`{
			"id":"in_123",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !retriever.called {
		t.Fatal("expected Stripe subscription retrieval")
	}

	if !repo.updateRenewalCalled {
		t.Fatal("expected subscription renewal update")
	}

	if repo.renewalCustomerID != "cus_123" {
		t.Fatalf(
			"expected customer cus_123 got %s",
			repo.renewalCustomerID,
		)
	}

	if repo.renewalSubscriptionID != "sub_123" {
		t.Fatalf(
			"expected subscription sub_123 got %s",
			repo.renewalSubscriptionID,
		)
	}

	if !repo.renewalPeriodStart.Equal(periodStart) {
		t.Fatalf(
			"expected period start %v got %v",
			periodStart,
			repo.renewalPeriodStart,
		)
	}

	if !repo.renewalPeriodEnd.Equal(periodEnd) {
		t.Fatalf(
			"expected period end %v got %v",
			periodEnd,
			repo.renewalPeriodEnd,
		)
	}
}

func TestHandleWebhook_InvoicePaid_CreatesSubscriptionWhenRenewalNotFound(t *testing.T) {
	periodStart := time.Date(
		2026,
		time.October,
		11,
		14,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := periodStart.AddDate(0, 1, 0)

	repo := &MockRepository{
		planByPrice: &BillingPlan{ID: 13, StripePriceID: activationFixturePriceID},
		plan: &BillingPlan{
			ID:            13,
			StripePriceID: activationFixturePriceID,
		},

		updateRenewalErr: ErrSubscriptionNotFound,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               19,
			PlanID:               13,
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "sub_123",
		},
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	retriever := &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			periodStart,
			periodEnd,
		),
	}

	service.subscriptionRetriever = retriever

	payload := stripeEventPayload(
		"invoice.paid",
		`{
			"id":"in_123",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.updateRenewalCalled {
		t.Fatal("expected renewal update attempt")
	}

	if !repo.getCheckoutSessionCalled {
		t.Fatal("expected checkout session lookup by subscription ID")
	}

	if repo.getCheckoutByCustomerCalled {
		t.Fatal("unsafe customer-only lookup must not execute")
	}

	if !repo.activateCalled {
		t.Fatal("expected subscription activation")
	}

	if repo.activatedUserID != 19 {
		t.Fatalf(
			"expected activated user ID 19 got %d",
			repo.activatedUserID,
		)
	}

	if repo.activatedPlanID != 13 {
		t.Fatalf(
			"expected activated plan ID 13 got %d",
			repo.activatedPlanID,
		)
	}

	if repo.activatedSubID != "sub_123" {
		t.Fatalf(
			"expected activated subscription sub_123 got %s",
			repo.activatedSubID,
		)

	}
}

func TestHandleWebhook_CheckoutSessionExpired_Success(t *testing.T) {
	repo := &MockRepository{}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	payload := stripeEventPayload(
		"checkout.session.expired",
		`{
			"id":"cs_expired_123",
			"object":"checkout.session"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.markExpiredCalled {
		t.Fatal("expected expired checkout update")
	}

	if repo.markedExpiredSession != "cs_expired_123" {
		t.Fatalf(
			"expected cs_expired_123 got %s",
			repo.markedExpiredSession,
		)
	}
}

func TestHandleWebhook_CheckoutSessionExpired_Error(t *testing.T) {
	expectedErr := errors.New("database error")

	repo := &MockRepository{
		markExpiredErr: expectedErr,
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	payload := stripeEventPayload(
		"checkout.session.expired",
		`{
			"id":"cs_expired_123",
			"object":"checkout.session"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v got %v",
			expectedErr,
			err,
		)
	}
}

func TestHandleWebhook_PAYGJobPosting_Success(t *testing.T) {
	payment := &payg.PostingPayment{
		ID:                      10,
		JobID:                   25,
		UserID:                  7,
		JobType:                 payg.JobTypeDomestic,
		AmountPence:             500,
		Currency:                "gbp",
		StripeCheckoutSessionID: "cs_test_123",
		Status:                  payg.PaymentStatusPending,
	}

	paygRepo := &mockPaygRepository{
		payment: payment,
	}

	paygService := payg.NewStripeService(
		paygRepo,
		payg.StripeConfig{},
		nil,
	)

	job := &jobs.Job{
		ID:       25,
		ClientID: 7,
		JobType:  payg.JobTypeDomestic,
		Title:    "Test domestic cleaning job",
		Status:   jobs.StatusPendingPayment,
	}

	jobsRepo := &mockJobsRepository{
		job: job,
	}

	jobsService := jobs.NewService(
		jobsRepo,
		nil,
		nil,
	)

	repo := &MockRepository{}

	secret := "whsec_test"

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		paygService,
		jobsService,
	)

	payload := []byte(`{
		"id":"evt_payg_test",
		"object":"event",
		"api_version":"` + stripe.APIVersion + `",
		"type":"checkout.session.completed",
		"data":{
			"object":{
				"id":"cs_test_123",
				"object":"checkout.session",
                                "mode":"payment",
                                "status":"complete",
                                "payment_status":"paid",
                                "amount_total":500,
                                "currency":"gbp",
                                "client_reference_id":"25",
				"payment_intent":"pi_test_123",
				"metadata":{
					"payment_type":"job_posting",
					"payment_id":"10",
					"job_id":"25",
					"user_id":"7",
					"job_type":"domestic"
				}
			}
		}
	}`)

	signed := signedStripeWebhook(payload, secret)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signed.Header,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if payment.Status != payg.PaymentStatusPaid {
		t.Fatalf(
			"expected payment status %s, got %s",
			payg.PaymentStatusPaid,
			payment.Status,
		)
	}

	if payment.StripePaymentIntentID != "pi_test_123" {
		t.Fatalf(
			"expected payment intent pi_test_123, got %s",
			payment.StripePaymentIntentID,
		)
	}

	if jobsRepo.updatedJob == nil {
		t.Fatal("expected job to be updated")
	}

	if jobsRepo.updatedJob.ID != 25 {
		t.Fatalf(
			"expected updated job ID 25, got %d",
			jobsRepo.updatedJob.ID,
		)
	}

	if jobsRepo.updatedJob.Status != jobs.StatusOpen {
		t.Fatalf(
			"expected job status %s, got %s",
			jobs.StatusOpen,
			jobsRepo.updatedJob.Status,
		)
	}
}

func TestHandleWebhook_PAYGJobPosting_MissingPaymentIntent(t *testing.T) {
	paygRepo := &mockPaygRepository{
		payment: &payg.PostingPayment{
			ID:                      10,
			JobID:                   25,
			UserID:                  7,
			JobType:                 payg.JobTypeDomestic,
			AmountPence:             500,
			Currency:                "gbp",
			StripeCheckoutSessionID: "cs_test_123",
			Status:                  payg.PaymentStatusPending,
		},
	}

	paygService := payg.NewStripeService(
		paygRepo,
		payg.StripeConfig{},
		nil,
	)

	jobsRepo := &mockJobsRepository{
		job: &jobs.Job{
			ID:       25,
			ClientID: 7,
			JobType:  payg.JobTypeDomestic,
			Status:   jobs.StatusPendingPayment,
		},
	}

	jobsService := jobs.NewService(
		jobsRepo,
		nil,
		nil,
	)

	service := NewService(
		&MockRepository{},
		StripeConfig{
			WebhookSecret: "whsec_test",
		},
		paygService,
		jobsService,
	)

	payload := []byte(`{
		"id":"evt_payg_missing_intent",
		"object":"event",
		"api_version":"` + stripe.APIVersion + `",
		"type":"checkout.session.completed",
		"data":{
			"object":{
				"id":"cs_test_123",
				"object":"checkout.session",
                                "mode":"payment",
                                "status":"complete",
                                "payment_status":"paid",
                                "amount_total":500,
                                "currency":"gbp",
                                "client_reference_id":"25",
				"metadata":{
					"payment_type":"job_posting",
					"payment_id":"10",
					"job_id":"25",
					"user_id":"7",
					"job_type":"domestic"
				}
			}
		}
	}`)

	signed := signedStripeWebhook(
		payload,
		"whsec_test",
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signed.Header,
	)

	if !errors.Is(err, ErrWebhookInvalid) {
		t.Fatalf(
			"expected ErrWebhookInvalid, got %v",
			err,
		)
	}

	if jobsRepo.updatedJob != nil {
		t.Fatal("expected job not to be published")
	}

	if paygRepo.payment.Status != payg.PaymentStatusPending {
		t.Fatal("invalid webhook changed payment status")
	}

	if paygRepo.payment.StripePaymentIntentID != "" {
		t.Fatal("invalid webhook recorded a payment intent")
	}
}

func TestHandleWebhook_PAYGJobPosting_AlreadyPaid(t *testing.T) {
	payment := &payg.PostingPayment{
		ID:                      10,
		JobID:                   25,
		UserID:                  7,
		JobType:                 payg.JobTypeDomestic,
		AmountPence:             500,
		Currency:                "gbp",
		StripeCheckoutSessionID: "cs_test_123",
		StripePaymentIntentID:   "pi_test_123",
		Status:                  payg.PaymentStatusPaid,
	}

	paygRepo := &mockPaygRepository{
		payment: payment,
	}

	paygService := payg.NewStripeService(
		paygRepo,
		payg.StripeConfig{},
		nil,
	)

	job := &jobs.Job{
		ID:       25,
		ClientID: 7,
		JobType:  payg.JobTypeDomestic,
		Status:   jobs.StatusOpen,
	}

	updateCalled := false

	jobsRepo := &mockJobsRepository{
		job: job,
		updateFunc: func(
			ctx context.Context,
			job *jobs.Job,
		) error {
			updateCalled = true
			return nil
		},
	}

	jobsService := jobs.NewService(
		jobsRepo,
		nil,
		nil,
	)

	service := NewService(
		&MockRepository{},
		StripeConfig{
			WebhookSecret: "whsec_test",
		},
		paygService,
		jobsService,
	)

	payload := []byte(`{
		"id":"evt_payg_duplicate",
		"object":"event",
		"api_version":"` + stripe.APIVersion + `",
		"type":"checkout.session.completed",
		"data":{
			"object":{
				"id":"cs_test_123",
				"object":"checkout.session",
                                "mode":"payment",
                                "status":"complete",
                                "payment_status":"paid",
                                "amount_total":500,
                                "currency":"gbp",
                                "client_reference_id":"25",
				"payment_intent":"pi_test_123",
				"metadata":{
					"payment_type":"job_posting",
					"payment_id":"10",
					"job_id":"25",
					"user_id":"7",
					"job_type":"domestic"
				}
			}
		}
	}`)

	signed := signedStripeWebhook(
		payload,
		"whsec_test",
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signed.Header,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if payment.Status != payg.PaymentStatusPaid {
		t.Fatalf(
			"expected payment to remain %s, got %s",
			payg.PaymentStatusPaid,
			payment.Status,
		)
	}

	if job.Status != jobs.StatusOpen {
		t.Fatalf(
			"expected job to remain %s, got %s",
			jobs.StatusOpen,
			job.Status,
		)
	}

	if updateCalled {
		t.Fatal("did not expect an already-open job to be updated")
	}
}

var _ Repository = (*MockRepository)(nil)

func TestHandleWebhook_InvoicePaymentFailed_Success(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}
	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusPastDue,
		},
	}

	payload := stripeEventPayload(
		"invoice.payment_failed",
		`{
			"id":"in_failed_123",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.updateStatusCalled {
		t.Fatal("expected subscription status update")
	}
	if repo.updatedCustomerID != "cus_123" {
		t.Fatalf("unexpected customer ID: %s", repo.updatedCustomerID)
	}
	if repo.updatedSubscriptionID != "sub_123" {
		t.Fatalf("unexpected subscription ID: %s", repo.updatedSubscriptionID)
	}
	if repo.updatedStatus != "past_due" {
		t.Fatalf("expected past_due, got %s", repo.updatedStatus)
	}
}

func TestHandleWebhook_InvoicePaymentFailed_AlreadyActive(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusActive,
		},
	}

	payload := stripeEventPayload(
		"invoice.payment_failed",
		`{
			"id":"in_failed_old",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.updateStatusCalled {
		t.Fatal("delayed payment failure must not downgrade an active subscription")
	}
}

func TestHandleWebhook_InvoicePaymentFailed_NoSubscription(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}
	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"invoice.payment_failed",
		`{
			"id":"in_failed_456",
			"object":"invoice",
			"customer":"cus_123"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.updateStatusCalled {
		t.Fatal("should not update a subscription without its ID")
	}
}

func TestHandleWebhook_CheckoutExpired_Success(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{}
	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"checkout.session.expired",
		`{
			"id":"cs_expired_123",
			"object":"checkout.session",
			"status":"expired"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.markExpiredCalled {
		t.Fatal("expected checkout expiry update")
	}
	if repo.markedExpiredSession != "cs_expired_123" {
		t.Fatalf(
			"unexpected checkout session: %s",
			repo.markedExpiredSession,
		)
	}
}

func TestHandleWebhook_InvoicePaid_StalePeriodIgnored(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{
		planByPrice:      &BillingPlan{ID: 2, StripePriceID: activationFixturePriceID},
		updateRenewalErr: ErrStaleSubscriptionPeriod,
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	start := time.Date(2026, time.October, 11, 12, 0, 0, 0, time.UTC)
	end := start.AddDate(0, 1, 0)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(start, end),
	}

	payload := stripeEventPayload(
		"invoice.paid",
		`{
			"id":"in_stale_123",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("stale renewal should be ignored: %v", err)
	}

	if !repo.updateRenewalCalled {
		t.Fatal("expected renewal attempt")
	}
	if repo.renewalSubscriptionID != "sub_123" {
		t.Fatalf(
			"unexpected subscription ID: %s",
			repo.renewalSubscriptionID,
		)
	}
	if repo.activateCalled {
		t.Fatal("stale invoice must not reactivate subscription")
	}
	if repo.getCheckoutByCustomerCalled {
		t.Fatal("stale invoice must not trigger checkout fallback")
	}
}

func TestHandleWebhook_CheckoutCompleted_CancelledSubscriptionIgnored(
	t *testing.T,
) {
	const secret = "whsec_test_secret"

	periodStart := time.Date(
		2026, time.October, 11, 12, 0, 0, 0, time.UTC,
	)
	periodEnd := periodStart.AddDate(0, 1, 0)

	repo := &MockRepository{
		markCompleteResult: true,
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},
	}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	subscription := activationPriceFixture(
		periodStart,
		periodEnd,
	)
	subscription.Status = stripe.SubscriptionStatusCanceled

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: subscription,
	}

	payload := stripeEventPayload(
		"checkout.session.completed",
		`{
			"id":"cs_123",
			"object":"checkout.session",
			"customer":"cus_123",
			"subscription":"sub_123",
			"metadata":{
				"user_id":"5",
				"plan_id":"2"
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected webhook error: %v", err)
	}

	if !repo.markCompleteCalled {
		t.Fatal("expected checkout session to be marked complete")
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal(
			"cancelled Stripe subscription must not be reactivated",
		)
	}
}

func TestHandleWebhook_SubscriptionUpdated_UnknownPrice(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{
		planByPriceErr: ErrPlanNotFound,
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusActive,
			Items: &stripe.SubscriptionItemList{
				Data: []*stripe.SubscriptionItem{
					{
						Price: &stripe.Price{
							ID: "price_unknown",
						},
					},
				},
			},
		},
	}

	payload := stripeEventPayload(
		"customer.subscription.updated",
		`{
			"id":"sub_123",
			"object":"subscription",
			"customer":"cus_123",
			"status":"active"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)

	if !errors.Is(err, ErrPlanNotFound) {
		t.Fatalf("expected ErrPlanNotFound, got %v", err)
	}

	if !repo.getPlanByPriceCalled {
		t.Fatal("expected Stripe price lookup")
	}

	if repo.updatePlanCalled {
		t.Fatal("must not update plan for unknown Stripe price")
	}
}

func TestHandleWebhook_SubscriptionUpdated_PlanUpdateFails(t *testing.T) {
	const secret = "whsec_test_secret"

	expectedErr := errors.New("database update failed")

	repo := &MockRepository{
		planByPrice: &BillingPlan{
			ID:            5,
			Name:          "Premium Monthly",
			StripePriceID: "price_premium_monthly",
		},
		reconcileErr: expectedErr,
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: &stripe.Subscription{
			ID:       "sub_123",
			Customer: &stripe.Customer{ID: "cus_123"},
			Status:   stripe.SubscriptionStatusActive,
			Items: &stripe.SubscriptionItemList{
				Data: []*stripe.SubscriptionItem{
					{
						Quantity: 1,
						Price: &stripe.Price{
							ID: "price_premium_monthly",
						},
					},
				},
			},
		},
	}

	payload := stripeEventPayload(
		"customer.subscription.updated",
		`{
			"id":"sub_123",
			"object":"subscription",
			"customer":"cus_123",
			"status":"active"
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected database error, got %v", err)
	}

	if !repo.getPlanByPriceCalled {
		t.Fatal("expected Stripe price lookup")
	}

	if !repo.reconcileCalled {
		t.Fatal("expected subscription plan update attempt")
	}

	if repo.reconcilePlanID != 5 {
		t.Fatalf("expected plan ID 5, got %d", repo.reconcilePlanID)
	}
}

func TestCreateCheckoutSession_CustomerCreationIdempotency(
	t *testing.T,
) {
	// This test changes Stripe's global backend.
	// Do not run it in parallel.

	expectedKey := "jobira-customer-create-user-5-v1"
	dbErr := errors.New("customer mapping insert failed")

	customerRequests := 0
	checkoutRequests := 0

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {

			case "/v1/customers":
				customerRequests++

				if r.Method != http.MethodPost {
					t.Errorf(
						"expected POST, got %s",
						r.Method,
					)
				}

				if got := r.Header.Get("Idempotency-Key"); got != expectedKey {
					t.Errorf(
						"expected idempotency key %q, got %q",
						expectedKey,
						got,
					)
				}

				w.Header().Set("Content-Type", "application/json")

				_, _ = w.Write([]byte(`{
					"id": "cus_test_123",
					"object": "customer"
				}`))

			case "/v1/customers/cus_test_123":
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}

				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{
		"id": "cus_test_123",
		"object": "customer",
		"metadata": {
			"user_id": "5"
		}
	}`))

			case "/v1/checkout/sessions":
				checkoutRequests++

				t.Error(
					"checkout session must not be created after customer mapping failure",
				)

				w.WriteHeader(http.StatusInternalServerError)

			default:
				t.Errorf(
					"unexpected Stripe request: %s %s",
					r.Method,
					r.URL.Path,
				)

				w.WriteHeader(http.StatusNotFound)
			}
		}),
	)
	defer server.Close()

	// Preserve the original Stripe backend.
	originalBackend := stripe.GetBackend(stripe.APIBackend)

	testBackend := stripe.GetBackendWithConfig(
		stripe.APIBackend,
		&stripe.BackendConfig{
			HTTPClient:        server.Client(),
			URL:               stripe.String(server.URL),
			MaxNetworkRetries: stripe.Int64(0),
		},
	)

	stripe.SetBackend(stripe.APIBackend, testBackend)

	t.Cleanup(func() {
		stripe.SetBackend(stripe.APIBackend, originalBackend)
	})

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            1,
			StripePriceID: "price_test",
		},
		email:       "test@example.com",
		customerErr: ErrCustomerNotFound,
		upsertErr:   dbErr,
	}

	service := NewService(
		repo,
		checkoutConfig(),
		nil,
		nil,
	)

	result, err := service.CreateCheckoutSession(
		context.Background(),
		5,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if result != nil {
		t.Fatalf(
			"expected nil checkout result, got %+v",
			result,
		)
	}

	if !errors.Is(err, dbErr) {
		t.Fatalf(
			"expected customer mapping error, got %v",
			err,
		)
	}

	if customerRequests != 1 {
		t.Fatalf(
			"expected 1 Stripe customer request, got %d",
			customerRequests,
		)
	}

	if checkoutRequests != 0 {
		t.Fatalf(
			"expected 0 checkout requests, got %d",
			checkoutRequests,
		)
	}
}

func TestCreateCheckoutSession_RepeatedCustomerIdempotency(
	t *testing.T,
) {
	expectedKey := "jobira-customer-create-user-5-v1"

	var receivedKeys []string
	checkoutRequests := 0

	server := httptest.NewServer(
		http.HandlerFunc(func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			switch r.URL.Path {
			case "/v1/customers":
				receivedKeys = append(
					receivedKeys,
					r.Header.Get("Idempotency-Key"),
				)

				w.Header().Set(
					"Content-Type",
					"application/json",
				)

				_, _ = w.Write([]byte(`{
					"id": "cus_test_123",
					"object": "customer"
				}`))

			case "/v1/customers/cus_test_123":
				if r.Method != http.MethodGet {
					t.Errorf("expected GET, got %s", r.Method)
				}

				w.Header().Set("Content-Type", "application/json")

				_, _ = w.Write([]byte(`{
		"id": "cus_test_123",
		"object": "customer",
		"metadata": {
			"user_id": "5"
		}
	}`))

			case "/v1/checkout/sessions":
				checkoutRequests++
				w.WriteHeader(http.StatusInternalServerError)

			default:
				t.Errorf(
					"unexpected Stripe request: %s",
					r.URL.Path,
				)
				w.WriteHeader(http.StatusNotFound)
			}
		}),
	)
	defer server.Close()

	originalBackend := stripe.GetBackend(stripe.APIBackend)

	testBackend := stripe.GetBackendWithConfig(
		stripe.APIBackend,
		&stripe.BackendConfig{
			HTTPClient:        server.Client(),
			URL:               stripe.String(server.URL),
			MaxNetworkRetries: stripe.Int64(0),
		},
	)

	stripe.SetBackend(stripe.APIBackend, testBackend)

	t.Cleanup(func() {
		stripe.SetBackend(stripe.APIBackend, originalBackend)
	})

	dbErr := errors.New("mapping insert failed")

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            1,
			StripePriceID: "price_test",
		},
		email:       "test@example.com",
		customerErr: ErrCustomerNotFound,
		upsertErr:   dbErr,
	}

	service := NewService(
		repo,
		checkoutConfig(),
		nil,
		nil,
	)

	for attempt := 1; attempt <= 2; attempt++ {
		result, err := service.CreateCheckoutSession(
			context.Background(),
			5,
			CreateCheckoutSessionRequest{
				PlanID: 1,
			},
		)

		if result != nil {
			t.Fatalf(
				"attempt %d: expected nil result",
				attempt,
			)
		}

		if !errors.Is(err, dbErr) {
			t.Fatalf(
				"attempt %d: expected mapping error, got %v",
				attempt,
				err,
			)
		}
	}

	if len(receivedKeys) != 1 {
		t.Fatalf(
			"expected 1 customer requests, got %d",
			len(receivedKeys),
		)
	}

	for i, key := range receivedKeys {
		if key != expectedKey {
			t.Errorf(
				"request %d: expected key %q, got %q",
				i+1,
				expectedKey,
				key,
			)
		}
	}

	if checkoutRequests != 0 {
		t.Fatalf(
			"expected 0 checkout requests, got %d",
			checkoutRequests,
		)
	}
}

func TestCreateCheckoutSession_ExistingCustomerEmailSync(t *testing.T) {
	customerUpdates := 0
	customerCreations := 0
	checkoutRequests := 0

	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodPost &&
			r.URL.Path == "/v1/customers":

			customerCreations++
			t.Error("existing customer must not be recreated")
			w.WriteHeader(http.StatusBadRequest)

		case r.Method == http.MethodPost &&
			r.URL.Path == "/v1/customers/cus_existing_123":

			customerUpdates++

			if err := r.ParseForm(); err != nil {
				t.Errorf("parse customer update: %v", err)
			}

			if got := r.PostForm.Get("email"); got != "updated@example.com" {
				t.Errorf("expected updated email, got %q", got)
			}

			_, _ = w.Write([]byte(`{
                "id": "cus_existing_123",
                "object": "customer",
                "email": "updated@example.com"
            }`))

		case r.Method == http.MethodGet &&
			r.URL.Path == "/v1/customers/cus_existing_123":

			_, _ = w.Write([]byte(`{
        "id": "cus_existing_123",
        "object": "customer",
        "metadata": {
            "user_id": "5"
        }
    }`))

		case r.Method == http.MethodPost &&
			r.URL.Path == "/v1/checkout/sessions":

			checkoutRequests++

			if err := r.ParseForm(); err != nil {
				t.Errorf("parse checkout request: %v", err)
			}

			if got := r.PostForm.Get("customer"); got != "cus_existing_123" {
				t.Errorf("expected existing customer, got %q", got)
			}

			_, _ = w.Write([]byte(`{
                "id": "cs_test_existing",
                "object": "checkout.session",
                "url": "https://checkout.stripe.com/test"
            }`))

		default:
			t.Errorf("unexpected Stripe request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	originalBackend := stripe.GetBackend(stripe.APIBackend)

	testBackend := stripe.GetBackendWithConfig(
		stripe.APIBackend,
		&stripe.BackendConfig{
			HTTPClient:        server.Client(),
			URL:               stripe.String(server.URL),
			MaxNetworkRetries: stripe.Int64(0),
		},
	)

	stripe.SetBackend(stripe.APIBackend, testBackend)

	t.Cleanup(func() {
		stripe.SetBackend(stripe.APIBackend, originalBackend)
	})

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            1,
			StripePriceID: "price_test",
		},
		email:      "updated@example.com",
		customerID: "cus_existing_123",
	}

	service := NewService(
		repo,
		checkoutConfig(),
		nil,
		nil,
	)

	result, err := service.CreateCheckoutSession(
		context.Background(),
		5,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if err != nil {
		t.Fatalf("CreateCheckoutSession failed: %v", err)
	}

	if result == nil {
		t.Fatal("expected checkout session response")
	}

	if customerCreations != 0 {
		t.Fatalf("expected zero customer creations, got %d", customerCreations)
	}

	if customerUpdates != 1 {
		t.Fatalf("expected one customer email update, got %d", customerUpdates)
	}

	if checkoutRequests != 1 {
		t.Fatalf("expected one checkout request, got %d", checkoutRequests)
	}
}

func TestCreateCheckoutSession_ExistingCustomerEmailSyncFailure(t *testing.T) {
	customerUpdates := 0
	checkoutRequests := 0

	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet &&
			r.URL.Path == "/v1/customers/cus_existing_123":

			// Return a customer belonging to the authenticated Jobira user.
			_, _ = w.Write([]byte(`{
        "id": "cus_existing_123",
        "object": "customer",
        "metadata": {
            "user_id": "5"
        }
    }`))

		case r.Method == http.MethodPost &&
			r.URL.Path == "/v1/customers/cus_existing_123":

			customerUpdates++

			// Simulate Stripe rejecting the email update.
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(`{
        "error": {
            "type": "invalid_request_error",
            "message": "Customer email update failed"
        }
    }`))

		case r.URL.Path == "/v1/checkout/sessions":

			checkoutRequests++
			t.Error("checkout must not proceed after email sync failure")
			w.WriteHeader(http.StatusInternalServerError)

		default:
			t.Errorf(
				"unexpected Stripe request: %s %s",
				r.Method,
				r.URL.Path,
			)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	originalBackend := stripe.GetBackend(stripe.APIBackend)

	testBackend := stripe.GetBackendWithConfig(
		stripe.APIBackend,
		&stripe.BackendConfig{
			HTTPClient:        server.Client(),
			URL:               stripe.String(server.URL),
			MaxNetworkRetries: stripe.Int64(0),
		},
	)

	stripe.SetBackend(stripe.APIBackend, testBackend)

	t.Cleanup(func() {
		stripe.SetBackend(stripe.APIBackend, originalBackend)
	})

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            1,
			StripePriceID: "price_test",
		},
		email:      "updated@example.com",
		customerID: "cus_existing_123",
	}

	service := NewService(
		repo,
		checkoutConfig(),
		nil,
		nil,
	)

	result, err := service.CreateCheckoutSession(
		context.Background(),
		5,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if err == nil {
		t.Fatal("expected Stripe email synchronization error")
	}

	if result != nil {
		t.Fatal("expected nil checkout response")
	}

	if customerUpdates != 1 {
		t.Fatalf(
			"expected one customer update attempt, got %d",
			customerUpdates,
		)
	}

	if checkoutRequests != 0 {
		t.Fatalf(
			"expected zero checkout requests, got %d",
			checkoutRequests,
		)
	}
}

func TestCreateCheckoutSession_CustomerOwnershipMismatch(t *testing.T) {
	customerGets := 0
	customerUpdates := 0
	checkoutRequests := 0

	server := httptest.NewServer(http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		w.Header().Set("Content-Type", "application/json")

		switch {
		case r.Method == http.MethodGet &&
			r.URL.Path == "/v1/customers/cus_existing_123":

			customerGets++

			_, _ = w.Write([]byte(`{
				"id": "cus_existing_123",
				"object": "customer",
				"metadata": {
					"user_id": "99"
				}
			}`))

		case r.Method == http.MethodPost &&
			r.URL.Path == "/v1/customers/cus_existing_123":

			customerUpdates++
			t.Error("must not update another user's Stripe customer")
			w.WriteHeader(http.StatusBadRequest)

		case r.URL.Path == "/v1/checkout/sessions":

			checkoutRequests++
			t.Error("must not create checkout for mismatched customer")
			w.WriteHeader(http.StatusBadRequest)

		default:
			t.Errorf("unexpected Stripe request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	originalBackend := stripe.GetBackend(stripe.APIBackend)

	testBackend := stripe.GetBackendWithConfig(
		stripe.APIBackend,
		&stripe.BackendConfig{
			HTTPClient:        server.Client(),
			URL:               stripe.String(server.URL),
			MaxNetworkRetries: stripe.Int64(0),
		},
	)

	stripe.SetBackend(stripe.APIBackend, testBackend)

	t.Cleanup(func() {
		stripe.SetBackend(stripe.APIBackend, originalBackend)
	})

	repo := &MockRepository{
		plan: &BillingPlan{
			ID:            1,
			StripePriceID: "price_test",
		},
		email:      "test@example.com",
		customerID: "cus_existing_123",
	}

	service := NewService(
		repo,
		checkoutConfig(),
		nil,
		nil,
	)

	result, err := service.CreateCheckoutSession(
		context.Background(),
		5,
		CreateCheckoutSessionRequest{
			PlanID: 1,
		},
	)

	if err == nil {
		t.Fatal("expected customer ownership verification error")
	}

	if result != nil {
		t.Fatal("expected nil checkout response")
	}

	if customerGets != 1 {
		t.Errorf("expected one ownership lookup, got %d", customerGets)
	}

	if customerUpdates != 0 {
		t.Errorf("expected zero customer updates, got %d", customerUpdates)
	}

	if checkoutRequests != 0 {
		t.Errorf("expected zero checkout requests, got %d", checkoutRequests)
	}
}

func TestCreateCheckoutSession_CustomerRecoveryFailures(t *testing.T) {
	newRepo := func() *MockRepository {
		return &MockRepository{
			plan: &BillingPlan{
				ID:            1,
				StripePriceID: "price_test",
			},
			email:       "test@example.com",
			customerErr: ErrCustomerNotFound,
		}
	}

	run := func(repo *MockRepository) error {
		t.Helper()

		service := NewService(
			repo,
			checkoutConfig(),
			nil,
			nil,
		)

		_, err := service.CreateCheckoutSession(
			context.Background(),
			5,
			CreateCheckoutSessionRequest{
				PlanID: 1,
			},
		)
		return err
	}

	t.Run("AttemptPersistenceFailure", func(t *testing.T) {
		repo := newRepo()
		dbErr := errors.New("attempt insert failed")
		repo.customerAttemptErr = dbErr

		err := run(repo)

		if !errors.Is(err, dbErr) {
			t.Fatalf("expected attempt error, got %v", err)
		}
		if repo.customerClaimCalls != 0 {
			t.Fatal("must not claim after attempt insert failure")
		}
	})

	t.Run("ClaimDatabaseFailure", func(t *testing.T) {
		repo := newRepo()
		dbErr := errors.New("claim update failed")
		repo.customerClaimErr = dbErr

		err := run(repo)

		if !errors.Is(err, dbErr) {
			t.Fatalf("expected claim error, got %v", err)
		}
	})

	t.Run("ConcurrentClaimRejected", func(t *testing.T) {
		repo := newRepo()

		repo.customerCreationAttempt = &BillingCustomerCreationAttempt{
			UserID:         5,
			IdempotencyKey: "jobira-customer-create-user-5-v1",
			Status:         "creating",
		}

		err := run(repo)

		if !errors.Is(err, ErrCustomerCreationInProgress) {
			t.Fatalf("expected creation in progress, got %v", err)
		}
		if repo.customerClaimCalls != 0 {
			t.Fatal("must not reclaim an existing creation")
		}
	})

	t.Run("ReconciliationBlocksRetry", func(t *testing.T) {
		repo := newRepo()

		repo.customerCreationAttempt = &BillingCustomerCreationAttempt{
			UserID:         5,
			IdempotencyKey: "jobira-customer-create-user-5-v1",
			Status:         "reconciliation_required",
		}

		err := run(repo)

		if !errors.Is(err, ErrCustomerReconciliationRequired) {
			t.Fatalf("expected reconciliation error, got %v", err)
		}
		if repo.customerClaimCalls != 0 {
			t.Fatal("must not reclaim an unresolved attempt")
		}
	})

	t.Run("InvalidRecordedCustomer", func(t *testing.T) {
		repo := newRepo()

		repo.customerCreationAttempt = &BillingCustomerCreationAttempt{
			UserID:         5,
			IdempotencyKey: "jobira-customer-create-user-5-v1",
			Status:         "created",
		}

		err := run(repo)

		if !errors.Is(err, ErrCustomerConflict) {
			t.Fatalf("expected customer conflict, got %v", err)
		}
	})
}

func TestCreateCheckoutSession_StripeRecoveryFailurePaths(t *testing.T) {
	tests := []struct {
		name              string
		stripeStatus      int
		stripeBody        string
		markCreatedErr    error
		reconciliationErr error
		expectedError     error
		expectedStatus    string
	}{
		{
			name:         "StripeHTTPFailure",
			stripeStatus: http.StatusInternalServerError,
			stripeBody: `{
				"error": {
					"type": "api_error",
					"message": "Stripe customer creation failed"
				}
			}`,
			expectedError:  ErrCustomerReconciliationRequired,
			expectedStatus: "reconciliation_required",
		},
		{
			name:         "StripeFailureAndReconciliationDBFailure",
			stripeStatus: http.StatusInternalServerError,
			stripeBody: `{
				"error": {
					"type": "api_error",
					"message": "Stripe unavailable"
				}
			}`,
			reconciliationErr: errors.New("reconciliation update failed"),
			expectedError:     ErrCustomerReconciliationRequired,
			expectedStatus:    "creating",
		},
		{
			name:         "CreatedCustomerPersistenceFailure",
			stripeStatus: http.StatusOK,
			stripeBody: `{
				"id": "cus_recovery_test",
				"object": "customer",
				"metadata": {
					"user_id": "5"
				}
			}`,
			markCreatedErr: errors.New("failed to persist Stripe customer ID"),
			expectedStatus: "creating",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			customerPosts := 0
			checkoutPosts := 0

			server := httptest.NewServer(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					switch r.URL.Path {
					case "/v1/customers":
						customerPosts++
						w.Header().Set("Content-Type", "application/json")
						w.WriteHeader(tc.stripeStatus)
						_, _ = w.Write([]byte(tc.stripeBody))

					case "/v1/checkout/sessions":
						checkoutPosts++
						t.Error("checkout must not be created")

					default:
						t.Errorf("unexpected Stripe request: %s", r.URL.Path)
						w.WriteHeader(http.StatusNotFound)
					}
				},
			))
			defer server.Close()

			originalBackend := stripe.GetBackend(stripe.APIBackend)

			testBackend := stripe.GetBackendWithConfig(
				stripe.APIBackend,
				&stripe.BackendConfig{
					HTTPClient:        server.Client(),
					URL:               stripe.String(server.URL),
					MaxNetworkRetries: stripe.Int64(0),
				},
			)

			stripe.SetBackend(stripe.APIBackend, testBackend)
			defer stripe.SetBackend(stripe.APIBackend, originalBackend)

			repo := &MockRepository{
				plan: &BillingPlan{
					ID:            1,
					StripePriceID: "price_test",
				},
				email:                  "test@example.com",
				customerErr:            ErrCustomerNotFound,
				customerMarkCreatedErr: tc.markCreatedErr,
				customerReconcileErr:   tc.reconciliationErr,
			}

			service := NewService(repo, checkoutConfig(), nil, nil)

			_, err := service.CreateCheckoutSession(
				context.Background(),
				5,
				CreateCheckoutSessionRequest{PlanID: 1},
			)

			if err == nil {
				t.Fatal("expected checkout failure")
			}

			if tc.expectedError != nil &&
				!errors.Is(err, tc.expectedError) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expectedError,
					err,
				)
			}

			if tc.markCreatedErr != nil &&
				!errors.Is(err, tc.markCreatedErr) {
				t.Fatalf("missing persistence error: %v", err)
			}

			if tc.reconciliationErr != nil &&
				!errors.Is(err, tc.reconciliationErr) {
				t.Fatalf("missing reconciliation error: %v", err)
			}

			if repo.customerCreationAttempt == nil ||
				repo.customerCreationAttempt.Status != tc.expectedStatus {
				t.Fatalf(
					"expected status %s, got %+v",
					tc.expectedStatus,
					repo.customerCreationAttempt,
				)
			}

			// A second checkout must not create another customer.
			_, retryErr := service.CreateCheckoutSession(
				context.Background(),
				5,
				CreateCheckoutSessionRequest{PlanID: 1},
			)

			if retryErr == nil {
				t.Fatal("unsafe retry unexpectedly succeeded")
			}

			if customerPosts != 1 {
				t.Fatalf(
					"expected exactly one customer POST, got %d",
					customerPosts,
				)
			}

			if checkoutPosts != 0 {
				t.Fatalf(
					"expected zero checkout POSTs, got %d",
					checkoutPosts,
				)
			}
		})
	}
}

func TestCreateCheckoutSession_StripeNetworkFailures(t *testing.T) {
	tests := []struct {
		name      string
		transport http.RoundTripper
	}{
		{
			name: "ConnectionFailure",
			transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/v1/customers" {
					t.Errorf("unexpected Stripe request: %s", r.URL.Path)
				}
				return nil, errors.New("simulated connection failure")
			}),
		},
		{
			name: "NetworkTimeout",
			transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
				if r.URL.Path != "/v1/customers" {
					t.Errorf("unexpected Stripe request: %s", r.URL.Path)
				}
				return nil, context.DeadlineExceeded
			}),
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Stripe's backend is global. Do not run these tests in parallel.
			originalBackend := stripe.GetBackend(stripe.APIBackend)

			customerPosts := 0
			client := &http.Client{
				Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
					if r.URL.Path == "/v1/customers" {
						customerPosts++
					}
					return tc.transport.RoundTrip(r)
				}),
			}

			testBackend := stripe.GetBackendWithConfig(
				stripe.APIBackend,
				&stripe.BackendConfig{
					HTTPClient:        client,
					URL:               stripe.String("http://stripe-network-test.invalid"),
					MaxNetworkRetries: stripe.Int64(0),
				},
			)

			stripe.SetBackend(stripe.APIBackend, testBackend)
			defer stripe.SetBackend(stripe.APIBackend, originalBackend)

			repo := &MockRepository{
				plan: &BillingPlan{
					ID:            1,
					StripePriceID: "price_test",
				},
				email:       "test@example.com",
				customerErr: ErrCustomerNotFound,
			}

			service := NewService(repo, checkoutConfig(), nil, nil)

			_, err := service.CreateCheckoutSession(
				context.Background(),
				5,
				CreateCheckoutSessionRequest{PlanID: 1},
			)
			if !errors.Is(err, ErrCustomerReconciliationRequired) {
				t.Fatalf("expected reconciliation required, got %v", err)
			}

			if repo.customerCreationAttempt == nil ||
				repo.customerCreationAttempt.Status != "reconciliation_required" {
				t.Fatalf(
					"expected reconciliation_required status, got %+v",
					repo.customerCreationAttempt,
				)
			}

			_, retryErr := service.CreateCheckoutSession(
				context.Background(),
				5,
				CreateCheckoutSessionRequest{PlanID: 1},
			)
			if !errors.Is(retryErr, ErrCustomerReconciliationRequired) {
				t.Fatalf("expected retry to be blocked, got %v", retryErr)
			}

			if customerPosts != 1 {
				t.Fatalf("expected one customer POST, got %d", customerPosts)
			}
		})
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) {
	return f(r)
}

func (m *MockRepository) ClaimWebhookEvent(
	ctx context.Context,
	eventID string,
	eventType string,
	token string,
) (bool, error) {
	return true, nil
}

func (m *MockRepository) MarkWebhookEventProcessed(
	ctx context.Context,
	eventID string,
	token string,
) error {
	return nil
}

func (m *MockRepository) MarkWebhookEventFailed(
	ctx context.Context,
	eventID string,
	token string,
) error {
	return nil
}

func (m *MockRepository) GetWebhookEventStatus(
	ctx context.Context,
	eventID string,
) (string, error) {
	return "processed", nil
}

func TestHandleWebhook_InvoicePaid_RejectsDifferentSubscription(t *testing.T) {
	periodStart := time.Date(
		2026,
		time.October,
		11,
		14,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := periodStart.AddDate(0, 1, 0)

	repo := &MockRepository{
		planByPrice:      &BillingPlan{ID: 2, StripePriceID: activationFixturePriceID},
		updateRenewalErr: ErrSubscriptionNotFound,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               19,
			PlanID:               13,
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "sub_different",
		},
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	retriever := &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			periodStart,
			periodEnd,
		),
	}

	service.subscriptionRetriever = retriever

	payload := stripeEventPayload(
		"invoice.paid",
		`{
			"id":"in_123",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err == nil || err.Error() != ErrWebhookInvalid.Error() {
		t.Fatalf("expected invalid webhook, got %v", err)
	}

	if !repo.getCheckoutSessionCalled {
		t.Fatal("expected exact subscription lookup")
	}

	if repo.getCheckoutByCustomerCalled {
		t.Fatal("customer-only lookup must not execute")
	}

	if repo.activateCalled {
		t.Fatal("unverified subscription must not activate")
	}
}

func TestHandleWebhook_InvoicePaid_RejectsUnboundCheckout(t *testing.T) {
	periodStart := time.Date(
		2026,
		time.October,
		11,
		14,
		0,
		0,
		0,
		time.UTC,
	)

	periodEnd := periodStart.AddDate(0, 1, 0)

	repo := &MockRepository{
		planByPrice:      &BillingPlan{ID: 2, StripePriceID: activationFixturePriceID},
		updateRenewalErr: ErrSubscriptionNotFound,
		checkoutSession: &CheckoutSessionRecord{
			UserID:               19,
			PlanID:               13,
			StripeCustomerID:     "cus_123",
			StripeSubscriptionID: "",
		},
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	retriever := &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(
			periodStart,
			periodEnd,
		),
	}

	service.subscriptionRetriever = retriever

	payload := stripeEventPayload(
		"invoice.paid",
		`{
			"id":"in_123",
			"object":"invoice",
			"customer":"cus_123",
			"parent":{
				"type":"subscription_details",
				"subscription_details":{
					"subscription":"sub_123"
				}
			}
		}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(
			payload,
			cfg.WebhookSecret,
		).Header,
	)

	if err == nil || err.Error() != ErrWebhookInvalid.Error() {
		t.Fatalf("expected invalid webhook, got %v", err)
	}

	if !repo.getCheckoutSessionCalled {
		t.Fatal("expected exact subscription lookup")
	}

	if repo.getCheckoutByCustomerCalled {
		t.Fatal("customer-only lookup must not execute")
	}

	if repo.activateCalled {
		t.Fatal("unverified subscription must not activate")
	}
}

func (m *MockRepository) RenewUserSubscriptionWithPlan(
	ctx context.Context,
	stripeCustomerID string,
	stripeSubscriptionID string,
	periodStart time.Time,
	periodEnd time.Time,
	planID uint,
	stripePriceID string,
) error {
	m.pricedRenewalCalled = true
	m.pricedRenewalPlanID = planID
	m.pricedRenewalPriceID = stripePriceID

	return m.UpdateUserSubscriptionRenewalByStripeIDs(
		ctx,
		stripeCustomerID,
		stripeSubscriptionID,
		periodStart,
		periodEnd,
	)
}

func (m *mockPaygRepository) CompletePaymentAtomic(
	ctx context.Context,
	paymentID uint,
	sessionID string,
	paymentIntentID string,
) (*payg.PostingPayment, error) {
	payment, err := m.GetByCheckoutSessionID(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if payment == nil ||
		payment.ID != paymentID ||
		payment.StripeCheckoutSessionID != sessionID {
		return nil, payg.ErrInvalidPayment
	}

	if payment.StripePaymentIntentID != "" &&
		payment.StripePaymentIntentID != paymentIntentID {
		return nil, payg.ErrInvalidPaymentIntent
	}

	if payment.Status == payg.PaymentStatusPaid {
		if payment.StripePaymentIntentID != paymentIntentID {
			return nil, payg.ErrInvalidPaymentIntent
		}

		return payment, nil
	}

	if payment.Status != payg.PaymentStatusPending {
		return nil, payg.ErrInvalidStatus
	}

	if err := m.SetStripePaymentIntent(
		ctx,
		paymentID,
		paymentIntentID,
	); err != nil {
		return nil, err
	}

	if err := m.UpdateStatus(
		ctx,
		paymentID,
		payg.PaymentStatusPaid,
	); err != nil {
		return nil, err
	}

	payment.StripePaymentIntentID = paymentIntentID
	payment.Status = payg.PaymentStatusPaid

	return payment, nil
}

func (m *mockJobsRepository) PublishPaidJobAtomic(
	ctx context.Context,
	jobID uint,
	countDaily bool,
	countUsage bool,
) (*jobs.Job, error) {
	job, err := m.GetByID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if job == nil {
		return nil, jobs.ErrJobNotFound
	}

	if job.Status == jobs.StatusOpen {
		return job, nil
	}

	if job.Status != jobs.StatusPendingPayment {
		return nil, jobs.ErrInvalidStatusTransition
	}

	published := *job
	published.Status = jobs.StatusOpen

	if err := m.Update(ctx, &published); err != nil {
		return nil, err
	}

	return &published, nil
}

func (m *MockRepository) AuthorizeCheckoutFamily(
	ctx context.Context,
	userID uint,
	planID uint,
) error {
	m.checkoutFamilyCalls++
	m.checkoutFamilyUserID = userID
	m.checkoutFamilyPlanID = planID

	return m.checkoutFamilyErr
}

func (m *mockPaygRepository) ListByUserID(ctx context.Context, userID uint) ([]payg.PostingPayment, error) {
	return []payg.PostingPayment{}, nil
}
