package usage

import (
	"context"
	"errors"
	"testing"
)

func runMonetisationSecurityCases(
	t *testing.T,
	enabled bool,
	allowed bool,
) {
	t.Helper()

	counts := []int{0, 1, 4}

	if !allowed {
		counts = []int{5, 6, 999}
	}

	for _, count := range counts {
		repo := &MockRepository{
			usage: &UserUsage{
				UserID:               5,
				ApplicationCount:     count,
				FreeApplicationsUsed: count,
				FreeApplicationLimit: 5,
				MonetisationEnabled:  enabled,
			},
		}

		err := NewService(repo).CanApply(
			context.Background(), 5,
		)

		if allowed && err != nil {
			t.Fatalf(
				"count=%d enabled=%v: unexpected error %v",
				count, enabled, err,
			)
		}

		if !allowed &&
			!errors.Is(err, ErrApplicationLimitReached) {
			t.Fatalf(
				"count=%d enabled=%v: expected denial, got %v",
				count, enabled, err,
			)
		}
	}
}

func TestMonetisationSecurityDisabledAllowed(t *testing.T) {
	runMonetisationSecurityCases(t, false, true)
}

func TestMonetisationSecurityDisabledExhausted(t *testing.T) {
	runMonetisationSecurityCases(t, false, false)
}

func TestMonetisationSecurityEnabledAllowed(t *testing.T) {
	runMonetisationSecurityCases(t, true, true)
}

func TestMonetisationSecurityEnabledExhausted(t *testing.T) {
	runMonetisationSecurityCases(t, true, false)
}
