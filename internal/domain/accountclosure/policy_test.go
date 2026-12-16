package accountclosure

import (
	"errors"
	"testing"
)

func TestProtectedAccountClosure(t *testing.T) {
	t.Run("active_account_enters_closing", func(t *testing.T) {
		state, err := RequestClosure(StateActive)
		if err != nil || state != StateClosing {
			t.Fatalf("state=%s error=%v", state, err)
		}
	})

	t.Run("repeated_request_is_idempotent", func(t *testing.T) {
		for _, current := range []State{
			StateClosing, StateClosed,
		} {
			state, err := RequestClosure(current)
			if err != nil || state != current {
				t.Fatalf("state=%s error=%v", state, err)
			}
		}
	})

	t.Run("invalid_state_denied", func(t *testing.T) {
		_, err := RequestClosure(State("unknown"))
		if !errors.Is(err, ErrInvalidState) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("closing_blocks_new_activity", func(t *testing.T) {
		if AllowsNewCommercialActivity(StateClosing) ||
			AllowsNewCommercialActivity(StateClosed) {
			t.Fatal("inactive account allowed new activity")
		}
	})

	t.Run("closing_blocks_public_discovery", func(t *testing.T) {
		if AllowsPublicDiscovery(StateClosing) ||
			AllowsPublicDiscovery(StateClosed) {
			t.Fatal("inactive account remains discoverable")
		}
	})

	t.Run("active_accounts_unaffected", func(t *testing.T) {
		if !AllowsNewCommercialActivity(StateActive) ||
			!AllowsPublicDiscovery(StateActive) {
			t.Fatal("active account incorrectly restricted")
		}
	})

	t.Run("outstanding_obligations_protected", func(t *testing.T) {
		cases := []Obligations{
			{ConfirmedBookings: 1},
			{OutstandingAgreements: 1},
			{UnresolvedDisputes: 1},
			{OutstandingPayments: 1},
		}

		for _, obligations := range cases {
			state, err := CompleteClosure(
				StateClosing, obligations,
			)
			if state != StateClosing ||
				!errors.Is(err, ErrOutstandingObligations) {
				t.Fatalf("state=%s error=%v", state, err)
			}
		}
	})

	t.Run("resolved_account_can_close", func(t *testing.T) {
		state, err := CompleteClosure(
			StateClosing, Obligations{},
		)
		if err != nil || state != StateClosed {
			t.Fatalf("state=%s error=%v", state, err)
		}
	})

	t.Run("direct_active_to_closed_denied", func(t *testing.T) {
		_, err := CompleteClosure(
			StateActive, Obligations{},
		)
		if !errors.Is(err, ErrInvalidState) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("invalid_obligation_count_denied", func(t *testing.T) {
		_, err := CompleteClosure(
			StateClosing,
			Obligations{ConfirmedBookings: -1},
		)
		if !errors.Is(err, ErrInvalidObligations) {
			t.Fatalf("unexpected error: %v", err)
		}
	})

	t.Run("unknown_state_fails_closed", func(t *testing.T) {
		if AllowsNewCommercialActivity(State("unknown")) ||
			AllowsPublicDiscovery(State("unknown")) {
			t.Fatal("unknown state granted access")
		}
	})
}
