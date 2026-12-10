package dealflow

import (
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
)

func offer(attempt int, amount int64) *OfferRequest {
	return &OfferRequest{
		ExpectedAttempt: attempt,
		UpsertRateAgreementRequest: bookings.UpsertRateAgreementRequest{
			AmountPence:   amount,
			Currency:      "GBP",
			RateType:      "hourly",
			PaymentMethod: "cash",
		},
	}
}

func requireError(t *testing.T, got, want error) {
	t.Helper()

	if !errors.Is(got, want) {
		t.Fatalf("expected %v, got %v", want, got)
	}
}

func TestDealFlowRules(t *testing.T) {
	t.Run("01_participant_authorization", func(t *testing.T) {
		side, err := ParticipantSide(10, 10, 20)
		requireError(t, err, nil)

		if side != SideClient {
			t.Fatal("expected client")
		}

		side, err = ParticipantSide(20, 10, 20)
		requireError(t, err, nil)

		if side != SideCleaner {
			t.Fatal("expected cleaner")
		}

		_, err = ParticipantSide(30, 10, 20)
		requireError(t, err, ErrForbidden)

		_, err = ParticipantSide(10, 10, 10)
		requireError(t, err, ErrForbidden)
	})

	t.Run("02_initial_client_offer", func(t *testing.T) {
		state := State{Status: StatusActive}

		requireError(t,
			ValidateNextOffer(state, SideClient, offer(0, 1250)),
			nil,
		)

		requireError(t,
			ValidateNextOffer(state, SideCleaner, offer(0, 1500)),
			ErrWrongTurn,
		)
	})

	t.Run("03_minimum_hourly_rate", func(t *testing.T) {
		for _, amount := range []int64{1, 1000, 1249} {
			requireError(t,
				offer(0, amount).NormalizeAndValidate(),
				ErrMinimumRate,
			)
		}

		for _, amount := range []int64{1250, 1500, 2500} {
			requireError(t,
				offer(0, amount).NormalizeAndValidate(),
				nil,
			)
		}
	})

	t.Run("04_fixed_price_and_direct_payments", func(t *testing.T) {
		req := offer(0, 5000)
		req.RateType = "fixed"

		for _, method := range []string{
			"cash", "bank_transfer", "other_direct",
		} {
			req.PaymentMethod = method
			requireError(t, req.NormalizeAndValidate(), nil)
		}

		req.PaymentMethod = "platform_commission"
		requireError(t, req.NormalizeAndValidate(), ErrInvalidOffer)
	})

	t.Run("05_four_alternating_attempts", func(t *testing.T) {
		state := State{Status: StatusActive}

		sides := []string{
			SideClient,
			SideCleaner,
			SideClient,
			SideCleaner,
		}

		amounts := []int64{1250, 1600, 1400, 1500}

		for i, side := range sides {
			requireError(t,
				ValidateNextOffer(state, side, offer(i, amounts[i])),
				nil,
			)

			state.AttemptCount++
			state.LastProposerSide = side
		}

		if state.AttemptCount != MaxAttempts {
			t.Fatal("expected four attempts")
		}

		requireError(t,
			ValidateNextOffer(state, SideClient, offer(4, 1450)),
			ErrAttemptLimit,
		)
	})

	t.Run("06_same_side_counteroffer_denied", func(t *testing.T) {
		state := State{
			Status:           StatusActive,
			AttemptCount:     1,
			LastProposerSide: SideClient,
		}

		requireError(t,
			ValidateNextOffer(state, SideClient, offer(1, 1500)),
			ErrWrongTurn,
		)

		requireError(t,
			ValidateNextOffer(state, SideCleaner, offer(1, 1500)),
			nil,
		)
	})

	t.Run("07_early_acceptance_and_rejection", func(t *testing.T) {
		state := State{
			Status:           StatusActive,
			AttemptCount:     1,
			LastProposerSide: SideClient,
		}

		status, err := ResolveDecision(
			state, SideCleaner,
			DecisionRequest{ExpectedAttempt: 1, Accept: true},
		)

		requireError(t, err, nil)

		if status != StatusAccepted {
			t.Fatal("expected accepted")
		}

		status, err = ResolveDecision(
			state, SideCleaner,
			DecisionRequest{ExpectedAttempt: 1, Accept: false},
		)

		requireError(t, err, nil)

		if status != StatusRejected {
			t.Fatal("expected rejected")
		}
	})

	t.Run("08_final_deal_or_no_deal", func(t *testing.T) {
		state := State{
			Status:           StatusActive,
			AttemptCount:     4,
			LastProposerSide: SideCleaner,
		}

		for _, accept := range []bool{true, false} {
			status, err := ResolveDecision(
				state, SideClient,
				DecisionRequest{ExpectedAttempt: 4, Accept: accept},
			)

			requireError(t, err, nil)

			expected := StatusRejected

			if accept {
				expected = StatusAccepted
			}

			if status != expected {
				t.Fatalf("expected %s, got %s", expected, status)
			}
		}

		_, err := ResolveDecision(
			state, SideCleaner,
			DecisionRequest{ExpectedAttempt: 4, Accept: true},
		)

		requireError(t, err, ErrWrongTurn)
	})

	t.Run("09_closed_negotiations_cannot_restart", func(t *testing.T) {
		for _, status := range []string{
			StatusAccepted, StatusRejected, StatusCancelled,
		} {
			state := State{
				Status:           status,
				AttemptCount:     2,
				LastProposerSide: SideCleaner,
			}

			requireError(t,
				ValidateNextOffer(state, SideClient, offer(2, 1500)),
				ErrNegotiationClosed,
			)

			_, err := ResolveDecision(
				state, SideClient,
				DecisionRequest{ExpectedAttempt: 2, Accept: true},
			)

			requireError(t, err, ErrNegotiationClosed)
		}
	})

	t.Run("10_stale_and_invalid_requests", func(t *testing.T) {
		state := State{
			Status:           StatusActive,
			AttemptCount:     2,
			LastProposerSide: SideCleaner,
		}

		requireError(t,
			ValidateNextOffer(state, SideClient, offer(1, 1500)),
			ErrStaleAttempt,
		)

		_, err := ResolveDecision(
			state, SideClient,
			DecisionRequest{ExpectedAttempt: 1, Accept: true},
		)

		requireError(t, err, ErrStaleAttempt)

		_, err = ResolveDecision(
			State{Status: StatusActive},
			SideClient,
			DecisionRequest{Accept: true},
		)

		requireError(t, err, ErrNoOffer)

		req := offer(0, 1500)
		req.Currency = "USD"

		requireError(t, req.NormalizeAndValidate(), ErrInvalidOffer)

		req = offer(0, 1500)
		req.RateType = "invalid"

		requireError(t, req.NormalizeAndValidate(), ErrInvalidOffer)
	})
}
