package billing

import (
	"context"
	"errors"
	"testing"

	"github.com/stripe/stripe-go/v86"
)

type retirementCheckoutMock struct {
	retrieved *stripe.CheckoutSession
	expired   *stripe.CheckoutSession
	getErr    error
	expireErr error

	getCalls    int
	expireCalls int

	requestedID  string
	expireParams *stripe.CheckoutSessionExpireParams
}

func (m *retirementCheckoutMock) Get(
	id string,
	params *stripe.CheckoutSessionParams,
) (*stripe.CheckoutSession, error) {
	m.getCalls++
	return m.retrieved, m.getErr
}

func (m *retirementCheckoutMock) Expire(
	id string,
	params *stripe.CheckoutSessionExpireParams,
) (*stripe.CheckoutSession, error) {
	m.expireCalls++
	m.requestedID = id
	m.expireParams = params

	return m.expired, m.expireErr
}

func TestRetirementCheckoutSecurity(t *testing.T) {
	const sessionID = "cs_test_retirement"
	const customerID = "cus_retirement"

	networkFailure := errors.New("stripe unavailable")

	session := func(
		id string,
		customer string,
		status string,
		mode string,
	) *stripe.CheckoutSession {
		return &stripe.CheckoutSession{
			ID: id,
			Customer: &stripe.Customer{
				ID: customer,
			},
			Status: stripe.CheckoutSessionStatus(status),
			Mode:   stripe.CheckoutSessionMode(mode),
		}
	}

	open := session(
		sessionID, customerID, "open", "subscription",
	)

	expired := session(
		sessionID, customerID, "expired", "subscription",
	)

	completed := session(
		sessionID, customerID, "complete", "subscription",
	)

	wrongCustomer := session(
		sessionID, "cus_other", "open", "subscription",
	)

	wrongSession := session(
		"cs_other", customerID, "open", "subscription",
	)

	wrongMode := session(
		sessionID, customerID, "open", "payment",
	)

	cases := []struct {
		name string

		retrieved *stripe.CheckoutSession
		expired   *stripe.CheckoutSession

		getErr    error
		expireErr error
		wantErr   error

		wantExpire int
	}{
		{
			name:       "open_checkout_expired",
			retrieved:  open,
			expired:    expired,
			wantExpire: 1,
		},
		{
			name:      "already_expired_idempotent",
			retrieved: expired,
		},
		{
			name:      "completed_requires_reconciliation",
			retrieved: completed,
			wantErr:   ErrRetirementCheckoutCompleted,
		},
		{
			name:      "wrong_customer_rejected",
			retrieved: wrongCustomer,
			wantErr:   ErrRetirementCheckoutConfirmation,
		},
		{
			name:      "wrong_session_rejected",
			retrieved: wrongSession,
			wantErr:   ErrRetirementCheckoutConfirmation,
		},
		{
			name:      "payg_checkout_protected",
			retrieved: wrongMode,
			wantErr:   ErrRetirementCheckoutConfirmation,
		},
		{
			name:    "nil_retrieval_rejected",
			wantErr: ErrRetirementCheckoutConfirmation,
		},
		{
			name:    "retrieval_failure",
			getErr:  networkFailure,
			wantErr: networkFailure,
		},
		{
			name:       "expiration_failure",
			retrieved:  open,
			expireErr:  networkFailure,
			wantErr:    networkFailure,
			wantExpire: 1,
		},
		{
			name:       "nil_expiration_confirmation",
			retrieved:  open,
			wantErr:    ErrRetirementCheckoutConfirmation,
			wantExpire: 1,
		},
		{
			name:       "wrong_expiration_confirmation",
			retrieved:  open,
			expired:    wrongSession,
			wantErr:    ErrRetirementCheckoutConfirmation,
			wantExpire: 1,
		},
		{
			name:       "still_open_confirmation_rejected",
			retrieved:  open,
			expired:    open,
			wantErr:    ErrRetirementCheckoutConfirmation,
			wantExpire: 1,
		},
		{
			name:       "completion_race_requires_reconciliation",
			retrieved:  open,
			expired:    completed,
			wantErr:    ErrRetirementCheckoutCompleted,
			wantExpire: 1,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			client := &retirementCheckoutMock{
				retrieved: tc.retrieved,
				expired:   tc.expired,
				getErr:    tc.getErr,
				expireErr: tc.expireErr,
			}

			err := expireRetirementCheckout(
				context.Background(),
				client,
				sessionID,
				customerID,
			)

			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("got %v, want %v", err, tc.wantErr)
			}

			if client.getCalls != 1 {
				t.Fatalf("unexpected retrieval count: %d",
					client.getCalls)
			}

			if client.expireCalls != tc.wantExpire {
				t.Fatalf("expiration calls: %d, want %d",
					client.expireCalls, tc.wantExpire)
			}

			if tc.wantExpire == 1 {
				if client.requestedID != sessionID ||
					client.expireParams == nil ||
					client.expireParams.IdempotencyKey == nil ||
					*client.expireParams.IdempotencyKey !=
						"jobira-retirement-expire-"+sessionID {
					t.Fatal("unsafe expiration request")
				}
			}
		})
	}

	t.Run("invalid_session_identifier", func(t *testing.T) {
		client := &retirementCheckoutMock{}

		err := expireRetirementCheckout(
			context.Background(),
			client,
			"invalid",
			customerID,
		)

		if !errors.Is(
			err, ErrRetirementCheckoutConfirmation,
		) || client.getCalls != 0 {
			t.Fatal("invalid session was accepted")
		}
	})

	t.Run("invalid_customer_identifier", func(t *testing.T) {
		client := &retirementCheckoutMock{}

		err := expireRetirementCheckout(
			context.Background(),
			client,
			sessionID,
			"",
		)

		if !errors.Is(
			err, ErrRetirementCheckoutConfirmation,
		) || client.getCalls != 0 {
			t.Fatal("invalid customer was accepted")
		}
	})

	t.Run("cancelled_context", func(t *testing.T) {
		ctx, cancel := context.WithCancel(
			context.Background(),
		)
		cancel()

		client := &retirementCheckoutMock{}

		err := expireRetirementCheckout(
			ctx,
			client,
			sessionID,
			customerID,
		)

		if !errors.Is(err, context.Canceled) ||
			client.getCalls != 0 ||
			client.expireCalls != 0 {
			t.Fatal("cancelled context reached Stripe")
		}
	})
}
