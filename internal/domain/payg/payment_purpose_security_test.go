package payg

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/stripe/stripe-go/v86"
)

func TestPaymentPurposeAuthorization(t *testing.T) {
	cases := []struct {
		name     string
		family   string
		purpose  string
		category string
		listing  string
	}{
		{"household rental", "household", "rental_cleaning", JobTypeEndOfTenancy, "shift"},
		{"household airbnb", "household", "airbnb_cleaning", JobTypeAirbnb, "shift"},
		{"household commercial", "household", "commercial_cleaning", JobTypeCommercial, "shift"},
		{"household recruitment", "household", "recruitment", JobTypeDomestic, "job"},
		{"business recruitment", "business_client", "recruitment", JobTypeDomestic, "job"},
		{"solo publishing", "solo", "personal_cleaning", JobTypeDomestic, "shift"},
		{"duo publishing", "duo", "personal_cleaning", JobTypeDomestic, "shift"},
		{"team publishing", "small_team", "personal_cleaning", JobTypeDomestic, "shift"},
		{"recruiter cleaning", "recruiter", "personal_cleaning", JobTypeDomestic, "shift"},
		{"missing family", "", "personal_cleaning", JobTypeDomestic, "shift"},
		{"unknown family", "unknown", "personal_cleaning", JobTypeDomestic, "shift"},
		{"missing purpose", "household", "", JobTypeDomestic, "shift"},
		{"invalid purpose", "household", "unknown", JobTypeDomestic, "shift"},
		{"invalid listing", "household", "personal_cleaning", JobTypeDomestic, "job"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			payment.JobType = tc.category
			payment.StripeCheckoutSessionID = ""

			jobService := jobs.NewService(
				&mockJobsRepository{
					family: tc.family,
					job: &jobs.Job{
						ID:          payment.JobID,
						ClientID:    payment.UserID,
						JobType:     tc.category,
						JobPurpose:  tc.purpose,
						ListingType: tc.listing,
						Status:      jobs.StatusPendingPayment,
					},
				},
				nil,
				nil,
			)

			repo := &mockPaygRepository{
				payment: payment,
				createFunc: func(context.Context, *PostingPayment) error {
					t.Fatal("unauthorized payment must not be created")
					return nil
				},
			}

			service := NewStripeServiceWithCheckoutCreator(
				repo,
				StripeConfig{
					SecretKey:  "sk_test_fake",
					SuccessURL: "http://localhost/success",
					CancelURL:  "http://localhost/cancel",
				},
				jobService,
				func(*stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
					t.Fatal("unauthorized checkout must not contact Stripe")
					return nil, nil
				},
			)

			_, err := service.CreatePayment(
				context.Background(),
				payment.JobID,
				payment.UserID,
				tc.category,
			)

			if err == nil {
				t.Fatal("expected payment authorization rejection")
			}

			_, err = service.CreateCheckoutSession(
				context.Background(),
				payment.ID,
				payment.JobID,
				payment.UserID,
				tc.category,
			)

			if err == nil {
				t.Fatal("expected checkout authorization rejection")
			}
		})
	}
}

func TestPaymentPurposeHTTPForbidden(t *testing.T) {
	for _, checkout := range []bool{false, true} {
		name := "create_payment"
		if checkout {
			name = "create_checkout"
		}

		t.Run(name, func(t *testing.T) {
			payment, _ := paymentEvidenceFixture()
			payment.JobType = JobTypeCommercial
			payment.StripeCheckoutSessionID = ""

			jobService := jobs.NewService(
				&mockJobsRepository{
					family: "household",
					job: &jobs.Job{
						ID:          20,
						ClientID:    30,
						JobType:     JobTypeCommercial,
						JobPurpose:  "commercial_cleaning",
						ListingType: "shift",
						Status:      jobs.StatusPendingPayment,
					},
				},
				nil,
				nil,
			)

			service := NewStripeServiceWithCheckoutCreator(
				&mockPaygRepository{
					payment: payment,
					createFunc: func(context.Context, *PostingPayment) error {
						t.Fatal("unauthorized payment creation")
						return nil
					},
				},
				StripeConfig{
					SecretKey:  "sk_test_fake",
					SuccessURL: "http://localhost/success",
					CancelURL:  "http://localhost/cancel",
				},
				jobService,
				func(*stripe.CheckoutSessionParams) (*stripe.CheckoutSession, error) {
					t.Fatal("unauthorized Stripe checkout")
					return nil, nil
				},
			)

			handler := NewHandler(service)

			req := httptest.NewRequest(
				http.MethodPost,
				"/",
				strings.NewReader(
					`{"payment_id":10,"job_id":20,"job_type":"commercial"}`,
				),
			)

			req = req.WithContext(identity.WithUser(
				req.Context(),
				identity.UserIdentity{
					UserID: 30,
					Role:   "client",
				},
			))

			recorder := httptest.NewRecorder()

			if checkout {
				handler.CreateCheckoutSession(recorder, req)
			} else {
				handler.CreatePayment(recorder, req)
			}

			if recorder.Code != http.StatusForbidden {
				t.Fatalf(
					"expected 403, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}
		})
	}
}
