package accountclosure

type FinancialObligations struct {
	Existing                         Obligations
	RenewableSubscriptions           int
	PendingPaymentAuthorizations     int
	OutstandingRecurringAppointments int
	PendingSeatPurchases             int
}

func (o FinancialObligations) Validate() error {
	if err := o.Existing.Validate(); err != nil {
		return err
	}

	if o.RenewableSubscriptions < 0 ||
		o.PendingPaymentAuthorizations < 0 ||
		o.OutstandingRecurringAppointments < 0 ||
		o.PendingSeatPurchases < 0 {
		return ErrInvalidObligations
	}

	return nil
}

func (o FinancialObligations) Outstanding() bool {
	return o.Existing.Outstanding() ||
		o.RenewableSubscriptions > 0 ||
		o.PendingPaymentAuthorizations > 0 ||
		o.OutstandingRecurringAppointments > 0 ||
		o.PendingSeatPurchases > 0
}

func CompleteFinancialClosure(
	current State,
	obligations FinancialObligations,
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

	return CompleteClosure(current, obligations.Existing)
}
