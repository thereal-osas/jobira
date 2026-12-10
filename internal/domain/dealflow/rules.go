package dealflow

import (
	"errors"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/domain/bookings"
)

const (
	MaxAttempts              = 4
	MinimumHourlyPence int64 = 1250

	SideClient  = "client"
	SideCleaner = "cleaner"

	StatusActive    = "active"
	StatusAccepted  = "accepted"
	StatusRejected  = "rejected"
	StatusCancelled = "cancelled"
)

var (
	ErrInvalidOffer      = errors.New("invalid DealFlow offer")
	ErrMinimumRate       = errors.New("minimum hourly rate is GBP 12.50")
	ErrAttemptLimit      = errors.New("final offer requires deal or no deal")
	ErrWrongTurn         = errors.New("offer must come from the opposite participant")
	ErrNegotiationClosed = errors.New("negotiation is closed")
	ErrStaleAttempt      = errors.New("negotiation attempt has changed")
	ErrForbidden         = errors.New("not a negotiation participant")
	ErrNoOffer           = errors.New("no offer available for decision")
)

type OfferRequest struct {
	ExpectedAttempt int `json:"expected_attempt"`
	bookings.UpsertRateAgreementRequest
	Note string `json:"note"`
}

type DecisionRequest struct {
	ExpectedAttempt int  `json:"expected_attempt"`
	Accept          bool `json:"accept"`
}

type State struct {
	Status           string `json:"status"`
	AttemptCount     int    `json:"attempt_count"`
	LastProposerSide string `json:"last_proposer_side,omitempty"`
}

func ParticipantSide(actorID, clientID, cleanerID uint) (string, error) {
	if actorID == 0 || clientID == 0 ||
		cleanerID == 0 || clientID == cleanerID {
		return "", ErrForbidden
	}

	switch actorID {
	case clientID:
		return SideClient, nil
	case cleanerID:
		return SideCleaner, nil
	default:
		return "", ErrForbidden
	}
}

func (r *OfferRequest) NormalizeAndValidate() error {
	if r.ExpectedAttempt < 0 ||
		r.ExpectedAttempt > MaxAttempts {
		return ErrInvalidOffer
	}

	if err := r.UpsertRateAgreementRequest.NormalizeAndValidate(); err != nil {
		return ErrInvalidOffer
	}

	r.Note = strings.TrimSpace(r.Note)

	if len([]rune(r.Note)) > 2000 {
		return ErrInvalidOffer
	}

	if r.RateType == bookings.RateTypeHourly &&
		r.AmountPence < MinimumHourlyPence {
		return ErrMinimumRate
	}

	return nil
}

func ValidateNextOffer(
	state State,
	side string,
	req *OfferRequest,
) error {
	if req == nil {
		return ErrInvalidOffer
	}

	if side != SideClient && side != SideCleaner {
		return ErrForbidden
	}

	if state.Status != StatusActive {
		return ErrNegotiationClosed
	}

	if state.AttemptCount < 0 ||
		state.AttemptCount > MaxAttempts {
		return ErrInvalidOffer
	}

	if req.ExpectedAttempt != state.AttemptCount {
		return ErrStaleAttempt
	}

	if state.AttemptCount == MaxAttempts {
		return ErrAttemptLimit
	}

	if state.AttemptCount == 0 {
		if side != SideClient {
			return ErrWrongTurn
		}
	} else {
		if state.LastProposerSide != SideClient &&
			state.LastProposerSide != SideCleaner {
			return ErrInvalidOffer
		}

		if state.LastProposerSide == side {
			return ErrWrongTurn
		}
	}

	return req.NormalizeAndValidate()
}

func ResolveDecision(
	state State,
	side string,
	req DecisionRequest,
) (string, error) {
	if side != SideClient && side != SideCleaner {
		return "", ErrForbidden
	}

	if state.Status != StatusActive {
		return "", ErrNegotiationClosed
	}

	if state.AttemptCount < 1 {
		return "", ErrNoOffer
	}

	if state.AttemptCount > MaxAttempts {
		return "", ErrInvalidOffer
	}

	if req.ExpectedAttempt != state.AttemptCount {
		return "", ErrStaleAttempt
	}

	if state.LastProposerSide != SideClient &&
		state.LastProposerSide != SideCleaner {
		return "", ErrInvalidOffer
	}

	if side == state.LastProposerSide {
		return "", ErrWrongTurn
	}

	if req.Accept {
		return StatusAccepted, nil
	}

	return StatusRejected, nil
}
