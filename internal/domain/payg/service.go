package payg

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/stripe/stripe-go/v86"

	checkoutsession "github.com/stripe/stripe-go/v86/checkout/session"
)

var (
	ErrInvalidInput         = errors.New("invalid input")
	ErrUnsupportedJob       = errors.New("unsupported job type")
	ErrPaymentNotFound      = errors.New("posting payment not found")
	ErrInvalidPayment       = errors.New("invalid posting payment")
	ErrInvalidStatus        = errors.New("invalid payment status")
	ErrDuplicatePayment     = errors.New("posting payment already exists")
	ErrInvalidStripeSession = errors.New("invalid stripe checkout session")
	ErrInvalidPaymentIntent = errors.New("invalid stripe payment intent")
	ErrCheckoutSessionError = errors.New("checkout session error")
)

type StripeConfig struct {
	SecretKey  string
	SuccessURL string
	CancelURL  string
}

type CheckoutSessionResponse struct {
	URL       string `json:"url"`
	SessionID string `json:"session_id"`
}

type StripeCheckoutCreator func(
	params *stripe.CheckoutSessionParams,
) (*stripe.CheckoutSession, error)

type Service struct {
	repo           Repository
	cfg            StripeConfig
	checkoutCreate StripeCheckoutCreator
	jobService     *jobs.Service
}

func NewService() *Service {
	return &Service{}
}

func NewStripeService(repo Repository, cfg StripeConfig, jobsService *jobs.Service) *Service {
	return &Service{
		repo:           repo,
		cfg:            cfg,
		checkoutCreate: checkoutsession.New,
		jobService:     jobsService,
	}
}

func NewStripeServiceWithCheckoutCreator(repo Repository, cfg StripeConfig, jobsService *jobs.Service, create StripeCheckoutCreator) *Service {
	return &Service{
		repo:           repo,
		cfg:            cfg,
		jobService:     jobsService,
		checkoutCreate: create,
	}
}

func (s *Service) GetPostingFee(ctx context.Context, jobType string) (*Postingfee, error) {
	if ctx == nil {
		return nil, ErrInvalidInput
	}

	jobType = strings.ToLower(strings.TrimSpace(jobType))

	if jobType == "" {
		return nil, ErrInvalidInput
	}

	var amountPence int

	switch jobType {
	case JobTypeDomestic:
		amountPence = 299

	case JobTypeDeepClean:
		amountPence = 399

	case JobTypeEndOfTenancy:
		amountPence = 499

	case JobTypeAirbnb:
		amountPence = 499

	case JobTypeCommercial:
		amountPence = 699
	case JobTypeRecruitment:
		amountPence = recruitmentPostingPricePence

	default:
		return nil, ErrUnsupportedJob
	}

	return &Postingfee{
		JobType:     jobType,
		AmountPence: amountPence,
		Currency:    "gbp",
	}, nil
}

func (s *Service) CreatePayment(ctx context.Context, jobID uint, userID uint, jobType string) (*PostingPayment, error) {
	if ctx == nil || jobID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	if s.repo == nil {
		return nil, ErrInvalidInput
	}

	fee, err := s.authoritativePostingFee(
		ctx, jobID, userID, jobType,
	)
	if err != nil {
		return nil, err
	}

	payment := &PostingPayment{
		JobID:       jobID,
		UserID:      userID,
		JobType:     fee.JobType,
		AmountPence: fee.AmountPence,
		Currency:    fee.Currency,
		Status:      PaymentStatusPending,
	}

	if err := s.repo.Create(ctx, payment); err != nil {
		return nil, err
	}

	return payment, nil
}

func (s *Service) CreateCheckoutSession(ctx context.Context, paymentID uint, jobID uint, userID uint, jobType string) (*CheckoutSessionResponse, error) {
	if ctx == nil || paymentID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}
	if strings.TrimSpace(s.cfg.SecretKey) == "" ||
		strings.TrimSpace(s.cfg.SuccessURL) == "" ||
		strings.TrimSpace(s.cfg.CancelURL) == "" {
		return nil, ErrCheckoutSessionError
	}

	if jobID == 0 || s.repo == nil {
		return nil, ErrInvalidInput
	}

	fee, err := s.authoritativePostingFee(
		ctx, jobID, userID, jobType,
	)
	if err != nil {
		return nil, err
	}

	payment, err := s.repo.GetByID(ctx, paymentID)
	if err != nil {
		return nil, err
	}

	if err := validateCheckoutEligibility(
		payment, paymentID, jobID, userID, fee,
	); err != nil {
		return nil, err
	}

	if strings.TrimSpace(payment.StripeCheckoutSessionID) != "" {
		return nil, ErrDuplicatePayment
	}

	stripe.Key = s.cfg.SecretKey

	params := &stripe.CheckoutSessionParams{
		Mode:               stripe.String("payment"),
		PaymentMethodTypes: stripe.StringSlice([]string{"card"}),
		ClientReferenceID:  stripe.String(strconv.FormatUint(uint64(jobID), 10)),
		SuccessURL:         stripe.String(s.cfg.SuccessURL),
		CancelURL:          stripe.String(s.cfg.CancelURL),

		LineItems: []*stripe.CheckoutSessionLineItemParams{
			{
				PriceData: &stripe.CheckoutSessionLineItemPriceDataParams{
					Currency: stripe.String("gbp"),
					ProductData: &stripe.CheckoutSessionLineItemPriceDataProductDataParams{
						Name: stripe.String("Jobira job posting"),
					},
					UnitAmount: stripe.Int64(int64(fee.AmountPence)),
				},
				Quantity: stripe.Int64(1),
			},
		},

		Metadata: map[string]string{
			"payment_type": "job_posting",
			"payment_id":   strconv.FormatUint(uint64(paymentID), 10),
			"job_id":       strconv.FormatUint(uint64(jobID), 10),
			"user_id":      strconv.FormatUint(uint64(userID), 10),
			"job_type":     fee.JobType,
		},
	}

	params.SetIdempotencyKey(
		"jobira-payg-checkout-" +
			strconv.FormatUint(uint64(paymentID), 10) +
			"-v1",
	)

	if s.checkoutCreate == nil {
		return nil, ErrCheckoutSessionError
	}

	session, err := s.checkoutCreate(params)
	if err != nil {
		return nil, err
	}

	if session == nil || strings.TrimSpace(session.ID) == "" ||
		strings.TrimSpace(session.URL) == "" {
		return nil, ErrCheckoutSessionError
	}

	if err := s.repo.SetStripeCheckoutSession(
		ctx,
		paymentID,
		session.ID,
	); err != nil {
		return nil, err
	}

	return &CheckoutSessionResponse{
		URL:       session.URL,
		SessionID: session.ID,
	}, nil
}

func (s *Service) CompletePayment(
	ctx context.Context,
	paymentID uint,
	sessionID string,
	paymentIntentID string,
) (*PostingPayment, error) {
	if ctx == nil ||
		s.repo == nil ||
		paymentID == 0 ||
		strings.TrimSpace(sessionID) == "" ||
		strings.TrimSpace(paymentIntentID) == "" {
		return nil, ErrInvalidInput
	}

	if sessionID != strings.TrimSpace(sessionID) ||
		paymentIntentID != strings.TrimSpace(paymentIntentID) {
		return nil, ErrInvalidInput
	}

	payment, err := s.repo.CompletePaymentAtomic(
		ctx,
		paymentID,
		sessionID,
		paymentIntentID,
	)

	if err != nil {
		return nil, err
	}

	if payment == nil ||
		payment.ID != paymentID ||
		payment.StripeCheckoutSessionID != sessionID ||
		payment.StripePaymentIntentID != paymentIntentID ||
		payment.Status != PaymentStatusPaid {
		return nil, ErrInvalidPayment
	}

	return payment, nil
}

// ListMine returns the user's job-posting payments, newest first.
func (s *Service) ListMine(ctx context.Context, userID uint) ([]PostingPayment, error) {
	if ctx == nil || userID == 0 {
		return nil, ErrInvalidInput
	}

	payments, err := s.repo.ListByUserID(ctx, userID)
	if err != nil {
		return nil, err
	}

	if payments == nil {
		payments = []PostingPayment{}
	}

	return payments, nil
}
