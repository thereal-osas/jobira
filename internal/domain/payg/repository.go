package payg

import "context"

type Repository interface {
	Create(ctx context.Context, payment *PostingPayment) error
	GetByID(ctx context.Context, id uint) (*PostingPayment, error)
	GetByJobID(ctx context.Context, jobID uint) (*PostingPayment, error)
	GetByCheckoutSessionID(ctx context.Context, sessionID string) (*PostingPayment, error)
	SetStripeCheckoutSession(ctx context.Context, paymentID uint, paymentIntentID string) error
	SetStripePaymentIntent(ctx context.Context, paymentID uint, paymentIntentID string) error
	CompletePaymentAtomic(ctx context.Context, paymentID uint, sessionID string, paymentIntentID string) (*PostingPayment, error)
	UpdateStatus(ctx context.Context, paymentID uint, status string) error
	ListByUserID(ctx context.Context, userID uint) ([]PostingPayment, error)
}
