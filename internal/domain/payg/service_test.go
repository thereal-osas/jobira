package payg

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/stripe/stripe-go/v86"
)

func TestService_GetPostingFee(t *testing.T) {
	service := NewService()
	ctx := context.Background()

	tests := []struct {
		name       string
		jobType    string
		wantAmount int
	}{
		{
			name:       "domestic",
			jobType:    "domestic",
			wantAmount: 299,
		},
		{
			name:       "deep clean",
			jobType:    "deep_clean",
			wantAmount: 399,
		},
		{
			name:       "end of tenancy",
			jobType:    "end_of_tenancy",
			wantAmount: 499,
		},
		{
			name:       "airbnb",
			jobType:    "airbnb",
			wantAmount: 499,
		},
		{
			name:       "commercial",
			jobType:    "commercial",
			wantAmount: 699,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result, err := service.GetPostingFee(ctx, tt.jobType)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}

			if result.AmountPence != tt.wantAmount {
				t.Fatalf(
					"expected %d pence, got %d",
					tt.wantAmount,
					result.AmountPence,
				)
			}

			if result.Currency != "gbp" {
				t.Fatalf(
					"expected gbp, got %s",
					result.Currency,
				)
			}
		})
	}
}

func TestService_GetPostingFee_NormalisesJobType(t *testing.T) {
	service := NewService()

	result, err := service.GetPostingFee(
		context.Background(),
		" AIRBNB ",
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result.AmountPence != 499 {
		t.Fatalf("expected 499 pence, got %d", result.AmountPence)
	}
}

func TestService_GetPostingFee_InvalidInput(t *testing.T) {
	service := NewService()

	_, err := service.GetPostingFee(
		context.Background(),
		"",
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput, got %v",
			err,
		)
	}
}

func TestService_GetPostingFee_UnsupportedJobType(t *testing.T) {
	service := NewService()

	_, err := service.GetPostingFee(
		context.Background(),
		"gardening",
	)

	if !errors.Is(err, ErrUnsupportedJob) {
		t.Fatalf(
			"expected ErrUnsupportedJob, got %v",
			err,
		)
	}
}

func TestService_GetPostingFee_NilContext(t *testing.T) {
	service := NewService()

	_, err := service.GetPostingFee(
		nil,
		"domestic",
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput, got %v",
			err,
		)
	}
}

type mockPaygRepository struct {
	payment *PostingPayment

	listByUserIDFunc func(
		ctx context.Context,
		userID uint,
	) ([]PostingPayment, error)

	getByIDFunc func(
		ctx context.Context,
		id uint,
	) (*PostingPayment, error)

	getByCheckoutSessionIDFunc func(
		ctx context.Context,
		sessionID string,
	) (*PostingPayment, error)

	setCheckoutSessionFunc func(
		ctx context.Context,
		paymentID uint,
		sessionID string,
	) error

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

	createFunc func(
		ctx context.Context,
		payment *PostingPayment,
	) error
}

func (m *mockPaygRepository) Create(
	ctx context.Context,
	payment *PostingPayment,
) error {
	if m.createFunc != nil {
		return m.createFunc(ctx, payment)
	}
	return nil
}

func (m *mockPaygRepository) GetByID(
	ctx context.Context,
	id uint,
) (*PostingPayment, error) {
	if m.getByIDFunc != nil {
		return m.getByIDFunc(ctx, id)
	}

	return m.payment, nil
}

func (m *mockPaygRepository) GetByJobID(
	ctx context.Context,
	jobID uint,
) (*PostingPayment, error) {
	return m.payment, nil
}

func (m *mockPaygRepository) GetByCheckoutSessionID(
	ctx context.Context,
	sessionID string,
) (*PostingPayment, error) {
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
	if m.setCheckoutSessionFunc != nil {
		return m.setCheckoutSessionFunc(
			ctx,
			paymentID,
			sessionID,
		)
	}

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

func (m *mockPaygRepository) UpdateStatus(
	ctx context.Context,
	paymentID uint,
	status string,
) error {
	if m.updateStatusFunc != nil {
		return m.updateStatusFunc(
			ctx,
			paymentID,
			status,
		)
	}

	return nil
}

func TestService_CreateCheckoutSession(t *testing.T) {
	ctx := context.Background()

	payment := &PostingPayment{
		ID:          1,
		JobID:       42,
		UserID:      7,
		JobType:     JobTypeAirbnb,
		AmountPence: 499,
		Currency:    "gbp",
		Status:      PaymentStatusPending,
	}

	repository := &mockPaygRepository{
		payment: payment,
	}

	var receivedParams *stripe.CheckoutSessionParams
	var savedSessionID string

	createCheckout := func(
		params *stripe.CheckoutSessionParams,
	) (*stripe.CheckoutSession, error) {
		receivedParams = params

		return &stripe.CheckoutSession{
			ID:  "cs_test_jobira_123",
			URL: "https://checkout.stripe.com/test-jobira",
		}, nil
	}

	repository.setCheckoutSessionFunc = func(
		ctx context.Context,
		paymentID uint,
		sessionID string,
	) error {
		savedSessionID = sessionID
		return nil
	}

	service := NewStripeServiceWithCheckoutCreator(
		repository,
		StripeConfig{
			SecretKey:  "sk_test_fake",
			SuccessURL: "http://localhost:3000/billing/success",
			CancelURL:  "http://localhost:3000/billing/cancel",
		},
		checkoutSecurityJobs(42, 7, JobTypeAirbnb, jobs.StatusPendingPayment),
		createCheckout,
	)

	result, err := service.CreateCheckoutSession(
		ctx,
		1,
		42,
		7,
		JobTypeAirbnb,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected checkout response")
	}

	if result.SessionID != "cs_test_jobira_123" {
		t.Fatalf(
			"expected session ID cs_test_jobira_123, got %s",
			result.SessionID,
		)
	}

	if result.URL != "https://checkout.stripe.com/test-jobira" {
		t.Fatalf(
			"unexpected checkout URL: %s",
			result.URL,
		)
	}

	if receivedParams == nil {
		t.Fatal("expected Stripe parameters")
	}

	if receivedParams.Mode == nil ||
		string(*receivedParams.Mode) != "payment" {
		t.Fatalf("expected Stripe payment mode")
	}

	if len(receivedParams.LineItems) != 1 {
		t.Fatalf(
			"expected 1 line item, got %d",
			len(receivedParams.LineItems),
		)
	}

	item := receivedParams.LineItems[0]

	if item.PriceData == nil {
		t.Fatal("expected PriceData")
	}

	if item.PriceData.UnitAmount == nil ||
		*item.PriceData.UnitAmount != 499 {
		t.Fatalf(
			"expected 499 pence, got %v",
			item.PriceData.UnitAmount,
		)
	}

	if receivedParams.Metadata["payment_type"] != "job_posting" {
		t.Fatalf("incorrect payment_type metadata")
	}

	if receivedParams.Metadata["payment_id"] != "1" {
		t.Fatalf("incorrect payment_id metadata")
	}

	if receivedParams.Metadata["job_id"] != "42" {
		t.Fatalf("incorrect job_id metadata")
	}

	if receivedParams.Metadata["user_id"] != "7" {
		t.Fatalf("incorrect user_id metadata")
	}

	if receivedParams.Metadata["job_type"] != JobTypeAirbnb {
		t.Fatalf("incorrect job_type metadata")
	}

	if savedSessionID != "cs_test_jobira_123" {
		t.Fatalf(
			"expected saved session ID, got %s",
			savedSessionID,
		)
	}
}

func TestService_CreateCheckoutSession_InvalidIDs(t *testing.T) {
	service := NewStripeServiceWithCheckoutCreator(
		&mockPaygRepository{},
		StripeConfig{
			SecretKey:  "sk_test_fake",
			SuccessURL: "http://localhost:3000/success",
			CancelURL:  "http://localhost:3000/cancel",
		},
		nil,
		func(
			params *stripe.CheckoutSessionParams,
		) (*stripe.CheckoutSession, error) {
			t.Fatal("Stripe should not be called")
			return nil, nil
		},
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		0,
		42,
		7,
		JobTypeAirbnb,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf(
			"expected ErrInvalidInput, got %v",
			err,
		)
	}
}

func TestService_CreateCheckoutSession_MissingStripeConfig(t *testing.T) {
	service := NewStripeServiceWithCheckoutCreator(
		&mockPaygRepository{},
		StripeConfig{},
		nil,
		func(
			params *stripe.CheckoutSessionParams,
		) (*stripe.CheckoutSession, error) {
			t.Fatal("Stripe should not be called")
			return nil, nil
		},
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		42,
		7,
		JobTypeAirbnb,
	)

	if !errors.Is(err, ErrCheckoutSessionError) {
		t.Fatalf(
			"expected ErrCheckoutSessionError, got %v",
			err,
		)
	}
}

func TestService_CreateCheckoutSession_WrongJob(t *testing.T) {
	repository := &mockPaygRepository{
		payment: &PostingPayment{
			ID:          1,
			JobID:       99,
			UserID:      7,
			JobType:     JobTypeAirbnb,
			AmountPence: 499,
			Currency:    "gbp",
			Status:      PaymentStatusPending,
		},
	}

	service := NewStripeServiceWithCheckoutCreator(
		repository,
		StripeConfig{
			SecretKey:  "sk_test_fake",
			SuccessURL: "http://localhost:3000/success",
			CancelURL:  "http://localhost:3000/cancel",
		},
		checkoutSecurityJobs(42, 7, JobTypeAirbnb, jobs.StatusPendingPayment),
		func(
			params *stripe.CheckoutSessionParams,
		) (*stripe.CheckoutSession, error) {
			t.Fatal("Stripe should not be called")
			return nil, nil
		},
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		42,
		7,
		JobTypeAirbnb,
	)

	if !errors.Is(err, ErrInvalidPayment) {
		t.Fatalf(
			"expected ErrInvalidPayment, got %v",
			err,
		)
	}
}

func TestService_CreateCheckoutSession_WrongAmount(t *testing.T) {
	repository := &mockPaygRepository{
		payment: &PostingPayment{
			ID:          1,
			JobID:       42,
			UserID:      7,
			JobType:     JobTypeAirbnb,
			AmountPence: 100,
			Currency:    "gbp",
			Status:      PaymentStatusPending,
		},
	}

	service := NewStripeServiceWithCheckoutCreator(
		repository,
		StripeConfig{
			SecretKey:  "sk_test_fake",
			SuccessURL: "http://localhost:3000/success",
			CancelURL:  "http://localhost:3000/cancel",
		},
		checkoutSecurityJobs(42, 7, JobTypeAirbnb, jobs.StatusPendingPayment),
		func(
			params *stripe.CheckoutSessionParams,
		) (*stripe.CheckoutSession, error) {
			t.Fatal("Stripe should not be called")
			return nil, nil
		},
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		42,
		7,
		JobTypeAirbnb,
	)

	if !errors.Is(err, ErrInvalidPayment) {
		t.Fatalf(
			"expected ErrInvalidPayment, got %v",
			err,
		)
	}
}

func TestService_CreateCheckoutSession_StripeError(t *testing.T) {
	repository := &mockPaygRepository{
		payment: &PostingPayment{
			ID:          1,
			JobID:       42,
			UserID:      7,
			JobType:     JobTypeAirbnb,
			AmountPence: 499,
			Currency:    "gbp",
			Status:      PaymentStatusPending,
		},
	}

	stripeErr := errors.New("stripe unavailable")

	service := NewStripeServiceWithCheckoutCreator(
		repository,
		StripeConfig{
			SecretKey:  "sk_test_fake",
			SuccessURL: "http://localhost:3000/success",
			CancelURL:  "http://localhost:3000/cancel",
		},
		checkoutSecurityJobs(42, 7, JobTypeAirbnb, jobs.StatusPendingPayment),
		func(
			params *stripe.CheckoutSessionParams,
		) (*stripe.CheckoutSession, error) {
			return nil, stripeErr
		},
	)

	_, err := service.CreateCheckoutSession(
		context.Background(),
		1,
		42,
		7,
		JobTypeAirbnb,
	)

	if !errors.Is(err, stripeErr) {
		t.Fatalf(
			"expected Stripe error, got %v",
			err,
		)
	}
}

func TestService_CompletePayment_Success(t *testing.T) {
	payment := &PostingPayment{
		StripeCheckoutSessionID: "cs_test_123",
		ID:                      10,
		JobID:                   25,
		UserID:                  7,
		Status:                  PaymentStatusPending,
	}

	setIntentCalled := false
	updateStatusCalled := false

	repo := &mockPaygRepository{
		getByCheckoutSessionIDFunc: func(
			ctx context.Context,
			sessionID string,
		) (*PostingPayment, error) {
			if sessionID != "cs_test_123" {
				t.Fatalf("expected session ID cs_test_123, got %s", sessionID)
			}

			return payment, nil
		},
		setStripePaymentIntentFunc: func(
			ctx context.Context,
			paymentID uint,
			paymentIntentID string,
		) error {
			setIntentCalled = true

			if paymentID != 10 {
				t.Fatalf("expected payment ID 10, got %d", paymentID)
			}

			if paymentIntentID != "pi_test_123" {
				t.Fatalf(
					"expected payment intent pi_test_123, got %s",
					paymentIntentID,
				)
			}

			return nil
		},
		updateStatusFunc: func(
			ctx context.Context,
			paymentID uint,
			status string,
		) error {
			updateStatusCalled = true

			if paymentID != 10 {
				t.Fatalf("expected payment ID 10, got %d", paymentID)
			}

			if status != PaymentStatusPaid {
				t.Fatalf(
					"expected status %s, got %s",
					PaymentStatusPaid,
					status,
				)
			}

			return nil
		},
	}

	service := NewService()

	service.repo = repo

	result, err := service.CompletePayment(
		context.Background(),
		10,
		"cs_test_123",
		"pi_test_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected payment result")
	}

	if result.Status != PaymentStatusPaid {
		t.Fatalf(
			"expected status %s, got %s",
			PaymentStatusPaid,
			result.Status,
		)
	}

	if result.StripePaymentIntentID != "pi_test_123" {
		t.Fatalf(
			"expected payment intent pi_test_123, got %s",
			result.StripePaymentIntentID,
		)
	}

	if !setIntentCalled {
		t.Fatal("expected SetStripePaymentIntent to be called")
	}

	if !updateStatusCalled {
		t.Fatal("expected UpdateStatus to be called")
	}
}

func TestService_CompletePayment_AlreadyPaid(t *testing.T) {
	payment := &PostingPayment{
		StripePaymentIntentID:   "pi_test_123",
		StripeCheckoutSessionID: "cs_test_123",
		ID:                      10,
		Status:                  PaymentStatusPaid,
	}

	setIntentCalled := false
	updateStatusCalled := false

	repo := &mockPaygRepository{
		getByCheckoutSessionIDFunc: func(
			ctx context.Context,
			sessionID string,
		) (*PostingPayment, error) {
			return payment, nil
		},
		setStripePaymentIntentFunc: func(
			ctx context.Context,
			paymentID uint,
			paymentIntentID string,
		) error {
			setIntentCalled = true
			return nil
		},
		updateStatusFunc: func(
			ctx context.Context,
			paymentID uint,
			status string,
		) error {
			updateStatusCalled = true
			return nil
		},
	}

	service := NewService()
	service.repo = repo

	result, err := service.CompletePayment(
		context.Background(),
		10,
		"cs_test_123",
		"pi_test_123",
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result != payment {
		t.Fatal("expected existing payment to be returned")
	}

	if setIntentCalled {
		t.Fatal("did not expect SetStripePaymentIntent for paid payment")
	}

	if updateStatusCalled {
		t.Fatal("did not expect UpdateStatus for paid payment")
	}
}

func TestService_CompletePayment_WrongPayment(t *testing.T) {
	repo := &mockPaygRepository{
		getByCheckoutSessionIDFunc: func(
			ctx context.Context,
			sessionID string,
		) (*PostingPayment, error) {
			return &PostingPayment{
				ID:     99,
				Status: PaymentStatusPending,
			}, nil
		},
	}

	service := NewService()
	service.repo = repo

	result, err := service.CompletePayment(
		context.Background(),
		10,
		"cs_test_123",
		"pi_test_123",
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidPayment) {
		t.Fatalf(
			"expected ErrInvalidPayment, got %v",
			err,
		)
	}
}

func TestService_CompletePayment_InvalidStatus(t *testing.T) {
	repo := &mockPaygRepository{
		getByCheckoutSessionIDFunc: func(
			ctx context.Context,
			sessionID string,
		) (*PostingPayment, error) {
			return &PostingPayment{
				StripeCheckoutSessionID: "cs_test_123",
				ID:                      10,
				Status:                  PaymentStatusFailed,
			}, nil
		},
	}

	service := NewService()
	service.repo = repo

	result, err := service.CompletePayment(
		context.Background(),
		10,
		"cs_test_123",
		"pi_test_123",
	)

	if result != nil {
		t.Fatalf("expected nil result, got %+v", result)
	}

	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf(
			"expected ErrInvalidStatus, got %v",
			err,
		)
	}
}

type mockJobsRepository struct {
	family string
	job    *jobs.Job
	err    error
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
	if m.err != nil {
		return nil, m.err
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

func testJobsService() *jobs.Service {
	repo := &mockJobsRepository{
		family: "household",
		job: &jobs.Job{
			ID:          25,
			ClientID:    7,
			JobType:     JobTypeDomestic,
			ListingType: "shift",
			JobPurpose:  "personal_cleaning",
			Status:      jobs.StatusPendingPayment,
		},
	}

	return jobs.NewService(
		repo,
		nil,
		nil,
	)
}

func TestService_CreatePayment(t *testing.T) {
	repo := &mockPaygRepository{}

	service := NewService()
	service.repo = repo
	service.jobService = testJobsService()

	result, err := service.CreatePayment(
		context.Background(),
		25,
		7,
		JobTypeDomestic,
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil {
		t.Fatal("expected payment")
	}

	if result.JobID != 25 {
		t.Fatalf("expected job ID 25, got %d", result.JobID)
	}

	if result.UserID != 7 {
		t.Fatalf("expected user ID 7, got %d", result.UserID)
	}

	if result.AmountPence != 299 {
		t.Fatalf("expected 299 pence, got %d", result.AmountPence)
	}

	if result.Currency != "gbp" {
		t.Fatalf("expected gbp, got %s", result.Currency)
	}

	if result.Status != PaymentStatusPending {
		t.Fatalf(
			"expected status %s, got %s",
			PaymentStatusPending,
			result.Status,
		)
	}
}

func TestService_CreatePayment_InvalidInput(t *testing.T) {
	service := NewService()

	_, err := service.CreatePayment(
		context.Background(),
		0,
		7,
		JobTypeDomestic,
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_CreatePayment_UnsupportedJobType(t *testing.T) {
	repo := &mockPaygRepository{}

	service := NewService()
	service.repo = repo
	service.jobService = testJobsService()

	_, err := service.CreatePayment(
		context.Background(),
		25,
		7,
		"gardening",
	)

	if !errors.Is(err, ErrUnsupportedJob) {
		t.Fatalf(
			"expected ErrUnsupportedJob, got %v",
			err,
		)
	}
}

func (m *mockPaygRepository) CompletePaymentAtomic(
	ctx context.Context,
	paymentID uint,
	sessionID string,
	paymentIntentID string,
) (*PostingPayment, error) {
	payment, err := m.GetByCheckoutSessionID(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if payment == nil ||
		payment.ID != paymentID ||
		payment.StripeCheckoutSessionID != sessionID {
		return nil, ErrInvalidPayment
	}

	if payment.StripePaymentIntentID != "" &&
		payment.StripePaymentIntentID != paymentIntentID {
		return nil, ErrInvalidPaymentIntent
	}

	if payment.Status == PaymentStatusPaid {
		if payment.StripePaymentIntentID != paymentIntentID {
			return nil, ErrInvalidPaymentIntent
		}

		return payment, nil
	}

	if payment.Status != PaymentStatusPending {
		return nil, ErrInvalidStatus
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
		PaymentStatusPaid,
	); err != nil {
		return nil, err
	}

	payment.StripePaymentIntentID = paymentIntentID
	payment.Status = PaymentStatusPaid

	return payment, nil
}

func (m *mockJobsRepository) ResolvePublishingFamily(
	ctx context.Context,
	userID uint,
	companyID *uint,
) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	if m.job == nil ||
		userID == 0 ||
		m.job.ClientID != userID ||
		companyID != nil ||
		m.family == "" {
		return "", jobs.ErrForbidden
	}

	return m.family, nil
}

func (m *mockPaygRepository) ListByUserID(ctx context.Context, userID uint) ([]PostingPayment, error) {
	if m.listByUserIDFunc != nil {
		return m.listByUserIDFunc(ctx, userID)
	}
	return []PostingPayment{}, nil
}
