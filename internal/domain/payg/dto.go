package payg

type CreatePaymentRequest struct {
	JobID   uint   `json:"job_id"`
	JobType string `json:"job_type"`
}

type CreateCheckoutSessionRequest struct {
	PaymentID uint   `json:"payment_id"`
	JobID     uint   `json:"job_id"`
	JobType   string `json:"job_type"`
}

type CheckoutSesisonResponseDTO struct {
	URL       string `json:"url"`
	SessionID string `json:"session_id"`
}
