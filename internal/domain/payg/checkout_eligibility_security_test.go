package payg

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/stripe/stripe-go/v86"
)

func checkoutSecurityJobs(
	jobID uint,
	userID uint,
	jobType string,
	status string,
) *jobs.Service {
	family := "household"
	purpose := "personal_cleaning"

	switch jobType {
	case JobTypeEndOfTenancy:
		family = "business_client"
		purpose = "rental_cleaning"
	case JobTypeAirbnb:
		family = "business_client"
		purpose = "airbnb_cleaning"
	case JobTypeCommercial:
		family = "business_client"
		purpose = "commercial_cleaning"
	}

	return jobs.NewService(
		&mockJobsRepository{
			family: family,
			job: &jobs.Job{
				ID:          jobID,
				ClientID:    userID,
				JobType:     jobType,
				ListingType: "shift",
				JobPurpose:  purpose,
				Status:      status,
			},
		},
		nil,
		nil,
	)
}

func TestCheckoutSecurityAuthoritativePricing(t *testing.T) {
	cases := []struct {
		jobType string
		amount  int
	}{
		{JobTypeDomestic, 299},
		{JobTypeDeepClean, 399},
		{JobTypeEndOfTenancy, 499},
		{JobTypeAirbnb, 499},
		{JobTypeCommercial, 699},
	}

	for _, tc := range cases {
		t.Run(tc.jobType, func(t *testing.T) {
			repo := &mockPaygRepository{}
			service := NewService()
			service.repo = repo
			service.jobService = checkoutSecurityJobs(
				25, 7, tc.jobType, jobs.StatusPendingPayment,
			)

			payment, err := service.CreatePayment(
				context.Background(), 25, 7, tc.jobType,
			)

			if err != nil {
				t.Fatal(err)
			}

			if payment.AmountPence != tc.amount ||
				payment.JobType != tc.jobType ||
				payment.Currency != "gbp" {
				t.Fatalf("incorrect authoritative payment: %+v", payment)
			}
		})
	}

	for _, tc := range cases {
		if tc.jobType == JobTypeDomestic {
			continue
		}

		t.Run("reject domestic price for "+tc.jobType, func(t *testing.T) {
			repo := &mockPaygRepository{
				createFunc: func(context.Context, *PostingPayment) error {
					t.Fatal("invalid payment must not be created")
					return nil
				},
			}

			service := NewService()
			service.repo = repo
			service.jobService = checkoutSecurityJobs(
				25, 7, tc.jobType, jobs.StatusPendingPayment,
			)

			_, err := service.CreatePayment(
				context.Background(), 25, 7, JobTypeDomestic,
			)

			if !errors.Is(err, ErrInvalidPayment) {
				t.Fatalf("expected invalid payment, got %v", err)
			}
		})
	}
}

func TestCheckoutSecurityJobEligibility(t *testing.T) {
	cases := []struct {
		name     string
		jobID    uint
		owner    uint
		status   string
		expected error
	}{
		{"wrong owner", 25, 8, jobs.StatusPendingPayment, ErrInvalidPayment},
		{"wrong job", 26, 7, jobs.StatusPendingPayment, ErrInvalidPayment},
		{"open", 25, 7, "open", ErrInvalidStatus},
		{"closed", 25, 7, "closed", ErrInvalidStatus},
		{"paused", 25, 7, "paused", ErrInvalidStatus},
		{"draft", 25, 7, "draft", ErrInvalidStatus},
		{"unknown", 25, 7, "unknown", ErrInvalidStatus},
		{"empty", 25, 7, "", ErrInvalidStatus},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service := NewService()
			service.repo = &mockPaygRepository{
				createFunc: func(context.Context, *PostingPayment) error {
					t.Fatal("ineligible job must not create a payment")
					return nil
				},
			}

			service.jobService = checkoutSecurityJobs(
				tc.jobID, tc.owner, JobTypeDomestic, tc.status,
			)

			_, err := service.CreatePayment(
				context.Background(), 25, 7, JobTypeDomestic,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}
		})
	}
}

func TestCheckoutSecurityPaymentState(t *testing.T) {
	for _, status := range []string{
		PaymentStatusPaid,
		PaymentStatusFailed,
		PaymentStatusCancelled,
		PaymentStatusExpired,
		"unknown",
		"",
	} {
		t.Run(status, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			applyCurrentCheckoutFixturePrice(payment)
			payment.Status = status

			fee := &Postingfee{
				JobType:     JobTypeDomestic,
				AmountPence: 299,
				Currency:    "gbp",
			}

			err := validateCheckoutEligibility(
				payment, 10, 20, 30, fee,
			)

			if !errors.Is(err, ErrInvalidStatus) {
				t.Fatalf("expected invalid status, got %v", err)
			}
		})
	}

	t.Run("pending payment with recorded intent", func(t *testing.T) {
		payment, _ := paymentEvidenceFixture()
		applyCurrentCheckoutFixturePrice(payment)
		payment.StripePaymentIntentID = "pi_existing"

		fee := &Postingfee{
			JobType:     JobTypeDomestic,
			AmountPence: 299,
			Currency:    "gbp",
		}

		err := validateCheckoutEligibility(
			payment, 10, 20, 30, fee,
		)

		if !errors.Is(err, ErrInvalidPaymentIntent) {
			t.Fatalf("expected invalid payment intent, got %v", err)
		}
	})
}

func TestCheckoutSecurityStripeCallProtection(t *testing.T) {
	cases := []struct {
		name      string
		change    func(*PostingPayment)
		jobStatus string
		expected  error
	}{
		{"wrong payment ID", func(p *PostingPayment) {
			p.ID = 11
		}, jobs.StatusPendingPayment, ErrInvalidPayment},

		{"wrong owner", func(p *PostingPayment) {
			p.UserID = 31
		}, jobs.StatusPendingPayment, ErrInvalidPayment},

		{"wrong job", func(p *PostingPayment) {
			p.JobID = 21
		}, jobs.StatusPendingPayment, ErrInvalidPayment},

		{"wrong currency", func(p *PostingPayment) {
			p.Currency = "usd"
		}, jobs.StatusPendingPayment, ErrInvalidPayment},

		{"wrong amount", func(p *PostingPayment) {
			p.AmountPence = 1
		}, jobs.StatusPendingPayment, ErrInvalidPayment},

		{"wrong job type", func(p *PostingPayment) {
			p.JobType = JobTypeCommercial
		}, jobs.StatusPendingPayment, ErrInvalidPayment},

		{"already paid", func(p *PostingPayment) {
			p.Status = PaymentStatusPaid
		}, jobs.StatusPendingPayment, ErrInvalidStatus},

		{"already published job", func(p *PostingPayment) {
		}, jobs.StatusOpen, ErrInvalidStatus},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			applyCurrentCheckoutFixturePrice(payment)
			tc.change(payment)

			service := NewStripeServiceWithCheckoutCreator(
				&mockPaygRepository{payment: payment},
				StripeConfig{
					SecretKey:  "sk_test_fake",
					SuccessURL: "http://localhost/success",
					CancelURL:  "http://localhost/cancel",
				},
				checkoutSecurityJobs(
					20, 30, JobTypeDomestic, tc.jobStatus,
				),
				func(*stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
					t.Fatal("Stripe must not be contacted")
					return nil, nil
				},
			)

			_, err := service.CreateCheckoutSession(
				context.Background(), 10, 20, 30, JobTypeDomestic,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, err)
			}
		})
	}
}
