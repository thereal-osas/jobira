package referrals

import (
	"context"
	"errors"
	"fmt"
	"testing"
)

type commercialRetryTestError string

func (e commercialRetryTestError) Error() string {
	return string(e)
}

func (e commercialRetryTestError) SQLState() string {
	return string(e)
}

func TestCommercialTransactionRetry(t *testing.T) {
	serialization := commercialRetryTestError("40001")
	deadlock := commercialRetryTestError("40P01")
	unique := commercialRetryTestError("23505")
	connection := commercialRetryTestError("08006")
	ordinary := errors.New("ordinary failure")

	cases := []struct {
		name          string
		failures      []error
		expectedCalls int
		expectedErr   error
	}{
		{"first_attempt_success", nil, 1, nil},
		{"serialization_recovery", []error{serialization}, 2, nil},
		{"deadlock_recovery", []error{deadlock}, 2, nil},
		{"mixed_conflicts", []error{serialization, deadlock}, 3, nil},
		{"retry_limit", []error{serialization, serialization, serialization}, 3, serialization},
		{"unique_violation", []error{unique}, 1, unique},
		{"connection_failure", []error{connection}, 1, connection},
		{"ordinary_failure", []error{ordinary}, 1, ordinary},
		{"wrapped_serialization", []error{fmt.Errorf("wrapped: %w", serialization)}, 2, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0

			result, err := retryCommercialTransaction(
				context.Background(),
				func() (int, error) {
					calls++

					if calls <= len(tc.failures) {
						return 0, tc.failures[calls-1]
					}

					return 42, nil
				},
			)

			if calls != tc.expectedCalls ||
				!errors.Is(err, tc.expectedErr) {
				t.Fatalf(
					"calls=%d result=%d error=%v",
					calls, result, err,
				)
			}

			if err == nil && result != 42 {
				t.Fatal("Successful result lost")
			}

			if err != nil && result != 0 {
				t.Fatal("Failed transaction returned a result")
			}
		})
	}

	t.Run("context_cancelled", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		defer cancel()

		calls := 0

		_, err := retryCommercialTransaction(
			ctx,
			func() (int, error) {
				calls++
				cancel()
				return 0, serialization
			},
		)

		if calls != 1 ||
			!errors.Is(err, context.Canceled) {
			t.Fatal("Cancellation failed", calls, err)
		}
	})
}
