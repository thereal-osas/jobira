package subscriptionaccess

import (
	"context"
	"errors"
	"testing"
)

func TestAllowanceErrorSecurityDaily(t *testing.T) {
	cases := []CleanerAccessStatus{
		{
			ApplicationCount:      3,
			FreeApplicationLimit:  5,
			ApplicationsToday:     5,
			DailyApplicationLimit: 5,
		},
		{
			ApplicationCount:      10,
			FreeApplicationLimit:  5,
			ApplicationsToday:     5,
			DailyApplicationLimit: 5,
			TrialActive:           true,
		},
		{
			ApplicationCount:      2,
			FreeApplicationLimit:  5,
			ApplicationsToday:     6,
			DailyApplicationLimit: 5,
		},
		{
			ApplicationCount:      0,
			FreeApplicationLimit:  5,
			DailyApplicationLimit: 0,
		},
	}

	for i, status := range cases {
		err := classifyApplicationAllowance(&status)

		if !errors.Is(err, ErrApplicationLimitReached) {
			t.Fatalf("case %d: expected application limit, got %v", i, err)
		}
	}
}

func TestAllowanceErrorSecurityLifetime(t *testing.T) {
	cases := []CleanerAccessStatus{
		{
			ApplicationCount:      5,
			FreeApplicationLimit:  5,
			DailyApplicationLimit: 5,
		},
		{
			ApplicationCount:      6,
			FreeApplicationLimit:  5,
			ApplicationsToday:     1,
			DailyApplicationLimit: 5,
		},
		{
			ApplicationCount:      5,
			FreeApplicationLimit:  5,
			ApplicationsToday:     5,
			DailyApplicationLimit: 5,
		},
		{
			ApplicationCount:      0,
			FreeApplicationLimit:  0,
			DailyApplicationLimit: 5,
		},
	}

	for i, status := range cases {
		err := classifyApplicationAllowance(&status)

		if !errors.Is(err, ErrApplicationLimitReached) {
			t.Fatalf("case %d: expected total limit, got %v", i, err)
		}
	}
}

func TestAllowanceErrorSecurityAllowedAndInvalid(t *testing.T) {
	cases := []struct {
		status   *CleanerAccessStatus
		expected error
	}{
		{
			&CleanerAccessStatus{CanApply: true, FreeApplicationLimit: 5},
			nil,
		},
		{
			&CleanerAccessStatus{
				CanApply:             true,
				Premium:              true,
				ApplicationCount:     100,
				PaidApplicationLimit: 999999,
			},
			nil,
		},
		{
			&CleanerAccessStatus{
				CanApply:         true,
				TrialActive:      true,
				ApplicationCount: 10,
			},
			nil,
		},
		{
			nil,
			ErrAccessNotFound,
		},
		{
			&CleanerAccessStatus{
				CanApply:         true,
				ApplicationCount: -1,
			},
			ErrAccessNotFound,
		},
		{
			&CleanerAccessStatus{
				ApplicationsToday: -1,
			},
			ErrAccessNotFound,
		},
	}

	for i, tc := range cases {
		err := classifyApplicationAllowance(tc.status)

		if !errors.Is(err, tc.expected) {
			t.Fatalf("case %d: expected %v, got %v",
				i, tc.expected, err)
		}
	}

	repo := &mockRepository{
		getCleanerAccessStatusFn: func(
			ctx context.Context,
			userID uint,
		) (*CleanerAccessStatus, error) {
			return &CleanerAccessStatus{
				UserID:                userID,
				ApplicationCount:      5,
				FreeApplicationLimit:  5,
				DailyApplicationLimit: 5,
			}, nil
		},
	}

	err := NewService(repo).EnsureCanApply(
		context.Background(), 7,
	)

	if !errors.Is(err, ErrApplicationLimitReached) {
		t.Fatalf("service returned incorrect allowance error: %v", err)
	}
}
