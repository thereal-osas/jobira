package payg

import (
	"context"
	"errors"
	"testing"
)

type atomicServiceTestRepository struct {
	Repository

	calls       int
	legacyCalls int

	paymentID uint
	sessionID string
	intentID  string

	result    *PostingPayment
	resultErr error
}

func (r *atomicServiceTestRepository) CompletePaymentAtomic(
	ctx context.Context,
	paymentID uint,
	sessionID string,
	intentID string,
) (*PostingPayment, error) {
	r.calls++
	r.paymentID = paymentID
	r.sessionID = sessionID
	r.intentID = intentID

	return r.result, r.resultErr
}

func (r *atomicServiceTestRepository) SetStripePaymentIntent(
	ctx context.Context,
	paymentID uint,
	intentID string,
) error {
	r.legacyCalls++
	return errors.New("legacy intent mutation called")
}

func (r *atomicServiceTestRepository) UpdateStatus(
	ctx context.Context,
	paymentID uint,
	status string,
) error {
	r.legacyCalls++
	return errors.New("legacy status mutation called")
}

func atomicServicePaidFixture() *PostingPayment {
	return &PostingPayment{
		ID:                      10,
		JobID:                   20,
		UserID:                  30,
		JobType:                 JobTypeDomestic,
		AmountPence:             500,
		Currency:                "gbp",
		StripeCheckoutSessionID: "cs_atomic",
		StripePaymentIntentID:   "pi_atomic",
		Status:                  PaymentStatusPaid,
	}
}

func TestAtomicServiceInputProtection(t *testing.T) {
	cases := []struct {
		name    string
		ctx     context.Context
		id      uint
		session string
		intent  string
	}{
		{"nil context", nil, 10, "cs_atomic", "pi_atomic"},
		{"zero payment ID", context.Background(), 0, "cs_atomic", "pi_atomic"},
		{"empty session", context.Background(), 10, "", "pi_atomic"},
		{"empty intent", context.Background(), 10, "cs_atomic", ""},
		{"blank session", context.Background(), 10, " ", "pi_atomic"},
		{"blank intent", context.Background(), 10, "cs_atomic", " "},
		{"padded session", context.Background(), 10, " cs_atomic ", "pi_atomic"},
		{"padded intent", context.Background(), 10, "cs_atomic", " pi_atomic "},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &atomicServiceTestRepository{}
			service := &Service{repo: repo}

			payment, err := service.CompletePayment(
				tc.ctx,
				tc.id,
				tc.session,
				tc.intent,
			)

			if payment != nil ||
				!errors.Is(err, ErrInvalidInput) ||
				repo.calls != 0 ||
				repo.legacyCalls != 0 {
				t.Fatalf("invalid request was not rejected safely: %v, %v", payment, err)
			}
		})
	}

	t.Run("missing repository", func(t *testing.T) {
		service := &Service{}

		payment, err := service.CompletePayment(
			context.Background(),
			10,
			"cs_atomic",
			"pi_atomic",
		)

		if payment != nil || !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v, %v", payment, err)
		}
	})
}

func TestAtomicServiceDelegation(t *testing.T) {
	for _, name := range []string{
		"successful completion",
		"exact paid replay",
	} {
		t.Run(name, func(t *testing.T) {
			repo := &atomicServiceTestRepository{
				result: atomicServicePaidFixture(),
			}

			service := &Service{repo: repo}

			payment, err := service.CompletePayment(
				context.Background(),
				10,
				"cs_atomic",
				"pi_atomic",
			)

			if err != nil || payment != repo.result {
				t.Fatalf("unexpected result: %v, %v", payment, err)
			}

			if repo.calls != 1 ||
				repo.legacyCalls != 0 ||
				repo.paymentID != 10 ||
				repo.sessionID != "cs_atomic" ||
				repo.intentID != "pi_atomic" {
				t.Fatal("service did not use exact atomic delegation")
			}
		})
	}
}

func TestAtomicServiceResultProtection(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*PostingPayment) *PostingPayment
	}{
		{
			"nil result",
			func(p *PostingPayment) *PostingPayment {
				return nil
			},
		},
		{
			"wrong payment ID",
			func(p *PostingPayment) *PostingPayment {
				p.ID = 99
				return p
			},
		},
		{
			"wrong checkout",
			func(p *PostingPayment) *PostingPayment {
				p.StripeCheckoutSessionID = "cs_other"
				return p
			},
		},
		{
			"wrong intent",
			func(p *PostingPayment) *PostingPayment {
				p.StripePaymentIntentID = "pi_other"
				return p
			},
		},
		{
			"missing intent",
			func(p *PostingPayment) *PostingPayment {
				p.StripePaymentIntentID = ""
				return p
			},
		},
		{
			"pending result",
			func(p *PostingPayment) *PostingPayment {
				p.Status = PaymentStatusPending
				return p
			},
		},
		{
			"failed result",
			func(p *PostingPayment) *PostingPayment {
				p.Status = PaymentStatusFailed
				return p
			},
		},
		{
			"cancelled result",
			func(p *PostingPayment) *PostingPayment {
				p.Status = PaymentStatusCancelled
				return p
			},
		},
		{
			"expired result",
			func(p *PostingPayment) *PostingPayment {
				p.Status = PaymentStatusExpired
				return p
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &atomicServiceTestRepository{
				result: tc.mutate(atomicServicePaidFixture()),
			}

			service := &Service{repo: repo}

			payment, err := service.CompletePayment(
				context.Background(),
				10,
				"cs_atomic",
				"pi_atomic",
			)

			if payment != nil ||
				!errors.Is(err, ErrInvalidPayment) ||
				repo.calls != 1 ||
				repo.legacyCalls != 0 {
				t.Fatalf("unsafe result accepted: %v, %v", payment, err)
			}
		})
	}
}

func TestAtomicServiceFailureProtection(t *testing.T) {
	cases := []struct {
		name string
		err  error
	}{
		{"duplicate intent", ErrInvalidPaymentIntent},
		{"duplicate payment", ErrDuplicatePayment},
		{"invalid status", ErrInvalidStatus},
		{"payment not found", ErrPaymentNotFound},
		{"invalid payment", ErrInvalidPayment},
		{"database failure", errors.New("database unavailable")},
		{"cancelled context", context.Canceled},
		{"database timeout", context.DeadlineExceeded},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &atomicServiceTestRepository{
				resultErr: tc.err,
			}

			service := &Service{repo: repo}

			payment, err := service.CompletePayment(
				context.Background(),
				10,
				"cs_atomic",
				"pi_atomic",
			)

			if payment != nil ||
				!errors.Is(err, tc.err) ||
				repo.calls != 1 ||
				repo.legacyCalls != 0 {
				t.Fatalf("unsafe failure handling: %v, %v", payment, err)
			}
		})
	}
}
