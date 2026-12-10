package billing

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/payg"
	"github.com/stripe/stripe-go/v86"
	"github.com/stripe/stripe-go/v86/webhook"
)

type MockRepository struct {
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

	updateRenewalCalled   bool
	renewalCustomerID     string
	renewalSubscriptionID string
	renewalPeriodStart    time.Time
	renewalPeriodEnd      time.Time
	updateRenewalErr      error

	markExpiredCalled    bool
	markedExpiredSession string
	markExpiredErr       error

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

	processedEvents map[string]bool
	markedEventType string
	eventCheckErr   error
	markEventErr    error
}

type MockStripeSubscriptionRetriever struct {
	subscription *stripe.Subscription
	err          error
	called       bool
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


func (m *MockRepository) IsWebhookEventProcessed(
	ctx context.Context,
	eventID string,
) (bool, error) {
	if m.eventCheckErr != nil {
		return false, m.eventCheckErr
	}

	return m.processedEvents[eventID], nil
}

func (m *MockRepository) MarkWebhookEventProcessed(
	ctx context.Context,
	eventID string,
	eventType string,
) error {
	if m.markEventErr != nil {
		return m.markEventErr
	}

	if m.processedEvents == nil {
		m.processedEvents = map[string]bool{}
	}

	m.processedEvents[eventID] = true
	m.markedEventType = eventType

	return nil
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
		subscription: testStripeSubscription(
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
	}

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

	if repo.activateCalled {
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
		subscription: testStripeSubscription(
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
		subscription: testStripeSubscription(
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

	repo := &MockRepository{}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	retriever := &MockStripeSubscriptionRetriever{
		subscription: testStripeSubscription(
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
		subscription: testStripeSubscription(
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

	if !repo.getCheckoutByCustomerCalled {
		t.Fatal("expected checkout session lookup by customer ID")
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
			ID:     10,
			JobID:  25,
			UserID: 7,
			Status: payg.PaymentStatusPending,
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
		subscription: testStripeSubscription(start, end),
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
	}

	service := NewService(
		repo,
		StripeConfig{
			WebhookSecret: secret,
		},
		nil,
		nil,
	)

	subscription := testStripeSubscription(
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

	if repo.activateCalled {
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

func TestHandleWebhook_RecordsProcessedEvent(t *testing.T) {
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
		`{"id":"cs_123","object":"checkout.session"}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !repo.processedEvents["evt_test"] {
		t.Fatal("expected event to be recorded")
	}

	if repo.markedEventType != "checkout.session.expired" {
		t.Fatalf("unexpected event type %q", repo.markedEventType)
	}
}

func TestHandleWebhook_SkipsDuplicateEvent(t *testing.T) {
	const secret = "whsec_test_secret"

	repo := &MockRepository{
		processedEvents: map[string]bool{"evt_test": true},
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"checkout.session.expired",
		`{"id":"cs_123","object":"checkout.session"}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if repo.markExpiredCalled {
		t.Fatal("expected duplicate event to be skipped")
	}
}

func TestHandleWebhook_FailedEventIsNotRecorded(t *testing.T) {
	const secret = "whsec_test_secret"

	processErr := errors.New("db down")

	repo := &MockRepository{
		markExpiredErr: processErr,
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"checkout.session.expired",
		`{"id":"cs_123","object":"checkout.session"}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if !errors.Is(err, processErr) {
		t.Fatalf("expected process error, got %v", err)
	}

	if repo.processedEvents["evt_test"] {
		t.Fatal("expected failed event to stay retryable")
	}
}

func TestHandleWebhook_EventCheckError(t *testing.T) {
	const secret = "whsec_test_secret"

	checkErr := errors.New("db down")

	repo := &MockRepository{
		eventCheckErr: checkErr,
	}

	service := NewService(
		repo,
		StripeConfig{WebhookSecret: secret},
		nil,
		nil,
	)

	payload := stripeEventPayload(
		"checkout.session.expired",
		`{"id":"cs_123","object":"checkout.session"}`,
	)

	err := service.HandleWebhook(
		context.Background(),
		payload,
		signedStripeWebhook(payload, secret).Header,
	)
	if !errors.Is(err, checkErr) {
		t.Fatalf("expected check error, got %v", err)
	}

	if repo.markExpiredCalled {
		t.Fatal("expected no processing when the check fails")
	}
}

func (m *mockPaygRepository) ListByUserID(
	ctx context.Context,
	userID uint,
) ([]payg.PostingPayment, error) {
	return nil, nil
}
