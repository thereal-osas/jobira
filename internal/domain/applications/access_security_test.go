package applications

import (
	"context"
	"errors"
	"testing"
)

func TestApplicationAccessSecurityAllowed(t *testing.T) {
	cases := []struct {
		name          string
		primary       bool
		legacy        bool
		expectedCalls int
	}{
		{"both configured", true, true, 2},
		{"primary only", true, false, 1},
		{"legacy only", false, true, 1},
		{"optional dependencies absent", false, false, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0

			check := func(ctx context.Context, id uint) error {
				if id != 25 {
					t.Fatalf("incorrect cleaner ID: %d", id)
				}

				calls++
				return nil
			}

			var primary applicationAccessCheck
			var legacy applicationAccessCheck

			if tc.primary {
				primary = check
			}

			if tc.legacy {
				legacy = check
			}

			err := evaluateApplicationAccess(
				context.Background(), 25, primary, legacy,
			)

			if err != nil || calls != tc.expectedCalls {
				t.Fatalf("error=%v calls=%d", err, calls)
			}
		})
	}
}

func TestApplicationAccessSecurityPrimaryDenial(t *testing.T) {
	for _, reason := range []string{
		"daily allowance exhausted",
		"lifetime allowance exhausted",
		"access lookup failed",
		"invalid access state",
	} {
		t.Run(reason, func(t *testing.T) {
			denied := errors.New(reason)
			legacyCalled := false

			primary := func(context.Context, uint) error {
				return denied
			}

			legacy := func(context.Context, uint) error {
				legacyCalled = true
				return nil
			}

			err := evaluateApplicationAccess(
				context.Background(), 25, primary, legacy,
			)

			if !errors.Is(err, denied) || legacyCalled {
				t.Fatalf(
					"error=%v legacyCalled=%v",
					err, legacyCalled,
				)
			}
		})
	}
}

func TestApplicationAccessSecurityLegacyDenial(t *testing.T) {
	for _, reason := range []string{
		"paid allowance exhausted",
		"free allowance exhausted",
		"subscription lookup failed",
		"usage lookup failed",
	} {
		t.Run(reason, func(t *testing.T) {
			denied := errors.New(reason)
			primaryCalled := false

			primary := func(context.Context, uint) error {
				primaryCalled = true
				return nil
			}

			legacy := func(context.Context, uint) error {
				return denied
			}

			err := evaluateApplicationAccess(
				context.Background(), 25, primary, legacy,
			)

			if !errors.Is(err, denied) || !primaryCalled {
				t.Fatalf(
					"error=%v primaryCalled=%v",
					err, primaryCalled,
				)
			}
		})
	}
}

func TestApplicationAccessSecurityInvalidRequests(t *testing.T) {
	cases := []struct {
		name      string
		id        uint
		cancelled bool
		expected  error
	}{
		{"zero cleaner", 0, false, ErrInvalidInput},
		{"cancelled request", 25, true, context.Canceled},
		{"invalid and cancelled", 0, true, ErrInvalidInput},
		{"valid request", 25, false, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(
				context.Background(),
			)
			defer cancel()

			if tc.cancelled {
				cancel()
			}

			calls := 0

			check := func(context.Context, uint) error {
				calls++
				return nil
			}

			err := evaluateApplicationAccess(
				ctx, tc.id, check, check,
			)

			if !errors.Is(err, tc.expected) {
				t.Fatalf(
					"expected %v, got %v",
					tc.expected, err,
				)
			}

			if tc.expected != nil && calls != 0 {
				t.Fatal("invalid request reached access checks")
			}

			if tc.expected == nil && calls != 2 {
				t.Fatalf("expected two checks, got %d", calls)
			}
		})
	}
}
