package accountclosure

import (
	"context"
	"errors"
	"testing"
)

type closureWorkflowStoreStub struct {
	target  ClosureSubscriptionTarget
	loadErr error
	saveErr error
	loads   int
	saves   int
}

func (s *closureWorkflowStoreStub) LoadClosureSubscription(
	context.Context, uint, string,
) (ClosureSubscriptionTarget, error) {
	s.loads++
	return s.target, s.loadErr
}

func (s *closureWorkflowStoreStub) SaveClosureCancellation(
	context.Context,
	ClosureSubscriptionTarget,
	SubscriptionCancellationEvidence,
) error {
	s.saves++
	return s.saveErr
}

type closureWorkflowResolverStub struct {
	evidence SubscriptionCancellationEvidence
	err      error
	calls    int
}

func (s *closureWorkflowResolverStub) Resolve(
	context.Context, string, string,
) (SubscriptionCancellationEvidence, error) {
	s.calls++
	return s.evidence, s.err
}

func TestClosureResolutionWorkflowAcceptance(t *testing.T) {
	failure := errors.New("controlled failure")

	cases := []struct {
		name   string
		change func(
			*closureWorkflowStoreStub,
			*closureWorkflowResolverStub,
		)
		expected error
		calls    int
		saves    int
	}{
		{"confirmed", nil, nil, 1, 1},

		{"foreign_account", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			s.target.UserID = 2
		}, ErrInvalidSubscription, 0, 0},

		{"foreign_subscription", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			s.target.SubscriptionID = "sub_foreign"
		}, ErrInvalidSubscription, 0, 0},

		{"missing_customer", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			s.target.CustomerID = ""
		}, ErrInvalidSubscription, 0, 0},

		{"ownership_lookup_failure", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			s.loadErr = failure
		}, failure, 0, 0},

		{"provider_failure", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			r.err = failure
		}, failure, 1, 0},

		{"foreign_provider_customer", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			r.evidence.CustomerID = "cus_foreign"
		}, ErrInvalidSubscription, 1, 0},

		{"foreign_provider_subscription", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			r.evidence.SubscriptionID = "sub_foreign"
		}, ErrInvalidSubscription, 1, 0},

		{"unconfirmed_cancellation", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			r.evidence.CancelAtPeriodEnd = false
		}, ErrCancellationUnconfirmed, 1, 0},

		{"persistence_failure", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			s.saveErr = failure
		}, failure, 1, 1},

		{"already_cancelled", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			r.evidence.Status = "canceled"
			r.evidence.CancelAtPeriodEnd = false
		}, nil, 1, 1},

		{"existing_deadline", func(s *closureWorkflowStoreStub, r *closureWorkflowResolverStub) {
			r.evidence.CancelAtPeriodEnd = false
			r.evidence.CancelAt = 1800000000
		}, nil, 1, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := &closureWorkflowStoreStub{
				target: ClosureSubscriptionTarget{
					UserID:         1,
					SubscriptionID: "sub_test",
					CustomerID:     "cus_test",
				},
			}

			resolver := &closureWorkflowResolverStub{
				evidence: SubscriptionCancellationEvidence{
					SubscriptionID:    "sub_test",
					CustomerID:        "cus_test",
					Status:            "active",
					CancelAtPeriodEnd: true,
				},
			}

			if tc.change != nil {
				tc.change(store, resolver)
			}

			workflow := NewClosureResolutionWorkflow(
				store, resolver,
			)

			evidence, err := workflow.Resolve(
				context.Background(), 1, "sub_test",
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}

			if store.loads != 1 ||
				resolver.calls != tc.calls ||
				store.saves != tc.saves {
				t.Fatalf(
					"unexpected calls: load=%d provider=%d save=%d",
					store.loads, resolver.calls, store.saves,
				)
			}

			if err != nil &&
				evidence != (SubscriptionCancellationEvidence{}) {
				t.Fatal("failed resolution returned success evidence")
			}

			if err == nil &&
				!cancellationConfirmed(evidence) {
				t.Fatal("successful resolution not confirmed")
			}
		})
	}
}
