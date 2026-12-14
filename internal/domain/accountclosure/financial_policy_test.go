package accountclosure

import (
	"errors"
	"testing"
)

func TestFinancialClosurePolicy(t *testing.T) {
	cases := []struct {
		name        string
		state       State
		obligations FinancialObligations
		want        State
		err         error
	}{
		{
			name:  "clear_account",
			state: StateClosing,
			want:  StateClosed,
		},
		{
			name:  "renewable_subscription",
			state: StateClosing,
			obligations: FinancialObligations{
				RenewableSubscriptions: 1,
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "pending_payment",
			state: StateClosing,
			obligations: FinancialObligations{
				PendingPaymentAuthorizations: 1,
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "recurring_appointments",
			state: StateClosing,
			obligations: FinancialObligations{
				OutstandingRecurringAppointments: 3,
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "pending_seat_purchase",
			state: StateClosing,
			obligations: FinancialObligations{
				PendingSeatPurchases: 1,
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "confirmed_booking",
			state: StateClosing,
			obligations: FinancialObligations{
				Existing: Obligations{
					ConfirmedBookings: 1,
				},
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "outstanding_agreement",
			state: StateClosing,
			obligations: FinancialObligations{
				Existing: Obligations{
					OutstandingAgreements: 1,
				},
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "unresolved_dispute",
			state: StateClosing,
			obligations: FinancialObligations{
				Existing: Obligations{
					UnresolvedDisputes: 1,
				},
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "outstanding_payment",
			state: StateClosing,
			obligations: FinancialObligations{
				Existing: Obligations{
					OutstandingPayments: 1,
				},
			},
			want: StateClosing,
			err:  ErrOutstandingObligations,
		},
		{
			name:  "invalid_financial_count",
			state: StateClosing,
			obligations: FinancialObligations{
				RenewableSubscriptions: -1,
			},
			want: StateClosing,
			err:  ErrInvalidObligations,
		},
		{
			name:  "active_cannot_bypass_closure",
			state: StateActive,
			want:  StateActive,
			err:   ErrInvalidState,
		},
		{
			name:  "closed_remains_closed",
			state: StateClosed,
			want:  StateClosed,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := CompleteFinancialClosure(
				tc.state,
				tc.obligations,
			)

			if !errors.Is(err, tc.err) {
				t.Fatalf("error=%v expected=%v", err, tc.err)
			}

			if got != tc.want {
				t.Fatalf("state=%s expected=%s", got, tc.want)
			}
		})
	}
}
