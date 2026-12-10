package referrals

import (
	"context"
	"errors"
	"time"
)

const commercialTransactionAttempts = 3

func commercialTransactionRetryable(err error) bool {
	if err == nil {
		return false
	}

	var state interface {
		SQLState() string
	}

	if !errors.As(err, &state) {
		return false
	}

	switch state.SQLState() {
	case "40001", "40P01":
		return true
	default:
		return false
	}
}

func retryCommercialTransaction[T any](
	ctx context.Context,
	execute func() (T, error),
) (T, error) {
	var empty T

	for attempt := 0; attempt < commercialTransactionAttempts; attempt++ {
		if err := ctx.Err(); err != nil {
			return empty, err
		}

		result, err := execute()

		if err == nil {
			return result, nil
		}

		if !commercialTransactionRetryable(err) ||
			attempt == commercialTransactionAttempts-1 {
			return empty, err
		}

		delay := time.Duration(attempt+1) * 25 * time.Millisecond
		timer := time.NewTimer(delay)

		select {
		case <-ctx.Done():
			timer.Stop()
			return empty, ctx.Err()
		case <-timer.C:
		}
	}

	return empty, ErrInvalidInput
}

func (r *SQLRepository) processCommercialVerifiedPayment(
	ctx context.Context,
	request commercialVerifiedPaymentRequest,
) (commercialVerifiedPaymentResult, error) {
	return retryCommercialTransaction(
		ctx,
		func() (commercialVerifiedPaymentResult, error) {
			return r.processCommercialVerifiedPaymentOnce(
				ctx, request,
			)
		},
	)
}

func (r *SQLRepository) ReverseCommercialPayment(
	ctx context.Context,
	evidence CommercialPaymentReversalEvidence,
) (CommercialPaymentReversalResult, error) {
	return retryCommercialTransaction(
		ctx,
		func() (CommercialPaymentReversalResult, error) {
			return r.reverseCommercialPaymentOnce(
				ctx, evidence,
			)
		},
	)
}
