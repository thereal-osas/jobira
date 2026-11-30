package payg

import (
	"testing"

	"github.com/stripe/stripe-go/v86"
)

func paymentEvidenceFixture() (
	*PostingPayment,
	*stripe.CheckoutSession,
) {
	payment := &PostingPayment{
		ID:                      10,
		JobID:                   20,
		UserID:                  30,
		JobType:                 "domestic",
		AmountPence:             500,
		Currency:                "gbp",
		StripeCheckoutSessionID: "cs_security_test",
		Status:                  PaymentStatusPending,
	}

	session := &stripe.CheckoutSession{
		ID:                "cs_security_test",
		Mode:              "payment",
		Status:            "complete",
		PaymentStatus:     "paid",
		Currency:          "gbp",
		AmountTotal:       500,
		ClientReferenceID: "20",
		PaymentIntent: &stripe.PaymentIntent{
			ID: "pi_security_test",
		},
		Metadata: map[string]string{
			"payment_type": "job_posting",
			"payment_id":   "10",
			"job_id":       "20",
			"user_id":      "30",
			"job_type":     "domestic",
		},
	}

	return payment, session
}

func TestPAYGEvidenceIdentityProtection(t *testing.T) {
	tests := []struct {
		name   string
		change func(*stripe.CheckoutSession)
	}{
		{"incorrect payment", func(s *stripe.CheckoutSession) {
			s.Metadata["payment_id"] = "11"
		}},
		{"incorrect job", func(s *stripe.CheckoutSession) {
			s.Metadata["job_id"] = "21"
		}},
		{"incorrect owner", func(s *stripe.CheckoutSession) {
			s.Metadata["user_id"] = "31"
		}},
		{"incorrect job type", func(s *stripe.CheckoutSession) {
			s.Metadata["job_type"] = "commercial"
		}},
		{"incorrect payment type", func(s *stripe.CheckoutSession) {
			s.Metadata["payment_type"] = "subscription"
		}},
		{"incorrect reference", func(s *stripe.CheckoutSession) {
			s.ClientReferenceID = "21"
		}},
		{"incorrect session", func(s *stripe.CheckoutSession) {
			s.ID = "cs_other"
		}},
		{"missing session", func(s *stripe.CheckoutSession) {
			s.ID = ""
		}},
		{"missing metadata", func(s *stripe.CheckoutSession) {
			s.Metadata = nil
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payment, session := paymentEvidenceFixture()
			test.change(session)

			if err := validatePaymentEvidence(payment, session); err == nil {
				t.Fatal("incorrect payment identity accepted")
			}
		})
	}
}

func TestPAYGEvidenceStripePaymentProtection(t *testing.T) {
	tests := []struct {
		name   string
		change func(*stripe.CheckoutSession)
	}{
		{"unpaid", func(s *stripe.CheckoutSession) {
			s.PaymentStatus = "unpaid"
		}},
		{"no payment required", func(s *stripe.CheckoutSession) {
			s.PaymentStatus = "no_payment_required"
		}},
		{"open checkout", func(s *stripe.CheckoutSession) {
			s.Status = "open"
		}},
		{"expired checkout", func(s *stripe.CheckoutSession) {
			s.Status = "expired"
		}},
		{"subscription mode", func(s *stripe.CheckoutSession) {
			s.Mode = "subscription"
		}},
		{"underpayment", func(s *stripe.CheckoutSession) {
			s.AmountTotal = 499
		}},
		{"overpayment", func(s *stripe.CheckoutSession) {
			s.AmountTotal = 501
		}},
		{"zero payment", func(s *stripe.CheckoutSession) {
			s.AmountTotal = 0
		}},
		{"incorrect currency", func(s *stripe.CheckoutSession) {
			s.Currency = "usd"
		}},
		{"missing currency", func(s *stripe.CheckoutSession) {
			s.Currency = ""
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payment, session := paymentEvidenceFixture()
			test.change(session)

			if err := validatePaymentEvidence(payment, session); err == nil {
				t.Fatal("invalid Stripe payment accepted")
			}
		})
	}
}

func TestPAYGEvidencePaymentIntentProtection(t *testing.T) {
	tests := []struct {
		name   string
		change func(*PostingPayment, *stripe.CheckoutSession)
	}{
		{"missing payment intent", func(p *PostingPayment, s *stripe.CheckoutSession) {
			s.PaymentIntent = nil
		}},
		{"empty payment intent", func(p *PostingPayment, s *stripe.CheckoutSession) {
			s.PaymentIntent.ID = ""
		}},
		{"pending intent mismatch", func(p *PostingPayment, s *stripe.CheckoutSession) {
			p.StripePaymentIntentID = "pi_other"
		}},
		{"paid intent mismatch", func(p *PostingPayment, s *stripe.CheckoutSession) {
			p.Status = PaymentStatusPaid
			p.StripePaymentIntentID = "pi_other"
		}},
		{"paid without recorded intent", func(p *PostingPayment, s *stripe.CheckoutSession) {
			p.Status = PaymentStatusPaid
		}},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payment, session := paymentEvidenceFixture()
			test.change(payment, session)

			if err := validatePaymentEvidence(payment, session); err == nil {
				t.Fatal("invalid payment intent accepted")
			}
		})
	}
}

func TestPAYGEvidenceValidPaymentsAndReplay(t *testing.T) {
	t.Run("valid pending payment", func(t *testing.T) {
		payment, session := paymentEvidenceFixture()

		if err := validatePaymentEvidence(payment, session); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("valid paid replay", func(t *testing.T) {
		payment, session := paymentEvidenceFixture()

		payment.Status = PaymentStatusPaid
		payment.StripePaymentIntentID = session.PaymentIntent.ID

		if err := validatePaymentEvidence(payment, session); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("valid pending recorded intent", func(t *testing.T) {
		payment, session := paymentEvidenceFixture()

		payment.StripePaymentIntentID = session.PaymentIntent.ID

		if err := validatePaymentEvidence(payment, session); err != nil {
			t.Fatal(err)
		}
	})

	for _, status := range []string{
		PaymentStatusFailed,
		PaymentStatusCancelled,
		PaymentStatusExpired,
		"unknown",
	} {
		t.Run(status, func(t *testing.T) {
			payment, session := paymentEvidenceFixture()
			payment.Status = status

			if err := validatePaymentEvidence(payment, session); err == nil {
				t.Fatal("invalid local payment state accepted")
			}
		})
	}
}
