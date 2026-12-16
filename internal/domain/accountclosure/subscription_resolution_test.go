package accountclosure

import (
	"context"
	"errors"
	"testing"
)

type closureCancellationProvider struct {
	current  SubscriptionCancellationEvidence
	result   SubscriptionCancellationEvidence
	readErr  error
	writeErr error
	reads    int
	writes   int
	key      string
}

func (p *closureCancellationProvider) GetSubscription(
	context.Context, string,
) (SubscriptionCancellationEvidence, error) {
	p.reads++
	return p.current, p.readErr
}

func (p *closureCancellationProvider) ScheduleCancellation(
	_ context.Context, _ string, key string,
) (SubscriptionCancellationEvidence, error) {
	p.writes++
	p.key = key
	return p.result, p.writeErr
}

func TestProtectedSubscriptionResolution(t *testing.T) {
	active := SubscriptionCancellationEvidence{
		SubscriptionID: "sub_fixture",
		CustomerID:     "cus_fixture",
		Status:         "active",
	}

	scheduled := active
	scheduled.CancelAtPeriodEnd = true

	cancelled := active
	cancelled.Status = "canceled"

	expired := active
	expired.Status = "incomplete_expired"

	deadline := active
	deadline.CancelAt = 2000000000

	foreign := active
	foreign.CustomerID = "cus_foreign"

	wrongSubscription := active
	wrongSubscription.SubscriptionID = "sub_foreign"

	unknown := scheduled
	unknown.Status = "unknown"

	failure := errors.New("provider unavailable")

	cases := []struct {
		name     string
		current  SubscriptionCancellationEvidence
		result   SubscriptionCancellationEvidence
		readErr  error
		writeErr error
		want     error
		writes   int
	}{
		{"schedule", active, scheduled, nil, nil, nil, 1},
		{"already_scheduled", scheduled, scheduled, nil, nil, nil, 0},
		{"already_cancelled", cancelled, cancelled, nil, nil, nil, 0},
		{"expired", expired, expired, nil, nil, nil, 0},
		{"existing_deadline", deadline, deadline, nil, nil, nil, 0},
		{"foreign_customer", foreign, scheduled, nil, nil, ErrInvalidSubscription, 0},
		{"foreign_subscription", wrongSubscription, scheduled, nil, nil, ErrInvalidSubscription, 0},
		{"provider_read_failure", active, scheduled, failure, nil, failure, 0},
		{"provider_write_failure", active, scheduled, nil, failure, failure, 1},
		{"unconfirmed", active, active, nil, nil, ErrCancellationUnconfirmed, 1},
		{"foreign_response", active, foreign, nil, nil, ErrInvalidSubscription, 1},
		{"unknown_response", active, unknown, nil, nil, ErrCancellationUnconfirmed, 1},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &closureCancellationProvider{
				current:  tc.current,
				result:   tc.result,
				readErr:  tc.readErr,
				writeErr: tc.writeErr,
			}

			service := NewSubscriptionCancellationService(p)

			_, err := service.Resolve(
				context.Background(),
				"sub_fixture", "cus_fixture",
			)

			if !errors.Is(err, tc.want) {
				t.Fatalf("want %v, got %v", tc.want, err)
			}

			if p.reads != 1 || p.writes != tc.writes {
				t.Fatalf("unexpected provider calls: %d/%d",
					p.reads, p.writes)
			}

			if p.writes > 0 &&
				p.key != "jobira-closure-sub_fixture" {
				t.Fatal("missing stable idempotency key")
			}
		})
	}
}
