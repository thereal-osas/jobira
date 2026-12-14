package accountclosure

import "errors"

type State string

const (
	StateActive  State = "active"
	StateClosing State = "closing"
	StateClosed  State = "closed"
)

var (
	ErrInvalidState           = errors.New("invalid account closure state")
	ErrOutstandingObligations = errors.New("outstanding account obligations")
	ErrInvalidObligations     = errors.New("invalid obligation count")
)

type Obligations struct {
	ConfirmedBookings     int
	OutstandingAgreements int
	UnresolvedDisputes    int
	OutstandingPayments   int
}

func (o Obligations) Validate() error {
	if o.ConfirmedBookings < 0 ||
		o.OutstandingAgreements < 0 ||
		o.UnresolvedDisputes < 0 ||
		o.OutstandingPayments < 0 {
		return ErrInvalidObligations
	}
	return nil
}

func (o Obligations) Outstanding() bool {
	return o.ConfirmedBookings > 0 ||
		o.OutstandingAgreements > 0 ||
		o.UnresolvedDisputes > 0 ||
		o.OutstandingPayments > 0
}

func RequestClosure(current State) (State, error) {
	switch current {
	case StateActive:
		return StateClosing, nil
	case StateClosing, StateClosed:
		return current, nil
	default:
		return current, ErrInvalidState
	}
}

func CompleteClosure(
	current State,
	obligations Obligations,
) (State, error) {
	if err := obligations.Validate(); err != nil {
		return current, err
	}

	if current == StateClosed {
		return StateClosed, nil
	}

	if current != StateClosing {
		return current, ErrInvalidState
	}

	if obligations.Outstanding() {
		return StateClosing, ErrOutstandingObligations
	}

	return StateClosed, nil
}

func AllowsNewCommercialActivity(state State) bool {
	return state == StateActive
}

func AllowsPublicDiscovery(state State) bool {
	return state == StateActive
}
