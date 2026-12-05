package billing

import (
	"errors"
	"fmt"
	"testing"
)

func TestCommercialDeferredRecoveryAcknowledgement(t *testing.T) {
	repositoryErr := errors.New("repository unavailable")

	cases := []struct {
		name     string
		input    error
		expected error
	}{
		{
			name: "01_success_preserved",
		},
		{
			name:  "02_deferred_acknowledged",
			input: errCommercialRecoveryDeferred,
		},
		{
			name:  "03_wrapped_deferred_acknowledged",
			input: fmt.Errorf("recovery: %w", errCommercialRecoveryDeferred),
		},
		{
			name:     "04_invalid_evidence_rejected",
			input:    ErrWebhookInvalid,
			expected: ErrWebhookInvalid,
		},
		{
			name:     "05_repository_failure_preserved",
			input:    repositoryErr,
			expected: repositoryErr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := acknowledgeDeferredCommercialRecovery(tc.input)

			if !errors.Is(got, tc.expected) {
				t.Fatalf("expected %v, got %v", tc.expected, got)
			}
		})
	}
}
