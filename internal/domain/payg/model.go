package payg

import "time"

const (
	JobTypeDomestic     = "domestic"
	JobTypeDeepClean    = "deep_clean"
	JobTypeEndOfTenancy = "end_of_tenancy"
	JobTypeAirbnb       = "airbnb"
	JobTypeCommercial   = "commercial"
	JobTypeRecruitment  = "recruitment"
)

const (
	PaymentStatusPending   = "pending"
	PaymentStatusPaid      = "paid"
	PaymentStatusFailed    = "failed"
	PaymentStatusCancelled = "cancelled"
	PaymentStatusExpired   = "expired"
)

type Postingfee struct {
	JobType     string `json:"job_type"`
	AmountPence int    `json:"amount_price"`
	Currency    string `json:"currency"`
}

type PostingPayment struct {
	ID                      uint      `json:"id"`
	JobID                   uint      `json:"job_id"`
	UserID                  uint      `json:"user_id"`
	JobType                 string    `json:"job_type"`
	AmountPence             int       `json:"amount_pence"`
	Currency                string    `json:"currency"`
	StripeCheckoutSessionID string    `json:"stripe_checkout_session_id,omitempty"`
	StripePaymentIntentID   string    `json:"stripe_payment_intent_id"`
	Status                  string    `json:"status"`
	CreatedAt               time.Time `json:"created_at"`
	UpdatedAt               time.Time `json:"updated_at"`
}
