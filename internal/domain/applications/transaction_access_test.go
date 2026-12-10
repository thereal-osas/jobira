package applications

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	subscriptionaccess "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

func TestTransactionalAccessSecurity_Primary(t *testing.T) {
	cases := []struct {
		name   string
		tx     *sql.Tx
		userID uint
	}{
		{"missing_transaction", nil, 20},
		{"missing_user", &sql.Tx{}, 0},
		{"both_missing", nil, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := subscriptionaccess.EnsureApplicationAccessInTransaction(
				context.Background(),
				tc.tx,
				tc.userID,
			)

			if !errors.Is(err, subscriptionaccess.ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
}

func TestTransactionalAccessSecurity_Legacy(t *testing.T) {
	cases := []struct {
		name   string
		tx     *sql.Tx
		userID uint
	}{
		{"missing_transaction", nil, 20},
		{"missing_user", &sql.Tx{}, 0},
		{"both_missing", nil, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := usagedomain.EnsureApplicationAccessInTransaction(
				context.Background(),
				tc.tx,
				tc.userID,
			)

			if !errors.Is(err, usagedomain.ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
}

func TestTransactionalAccessSecurity_Combined(t *testing.T) {
	cases := []struct {
		name   string
		tx     *sql.Tx
		userID uint
	}{
		{"missing_transaction", nil, 20},
		{"missing_user", &sql.Tx{}, 0},
		{"both_missing", nil, 0},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := ensureTransactionalApplicationAccess(
				context.Background(),
				tc.tx,
				tc.userID,
			)

			if !errors.Is(err, ErrInvalidInput) {
				t.Fatalf("expected invalid input, got %v", err)
			}
		})
	}
}

func TestTransactionalAccessSecurity_Cancellation(t *testing.T) {
	checks := []struct {
		name  string
		check func(context.Context, *sql.Tx, uint) error
	}{
		{
			"primary_cancelled",
			subscriptionaccess.EnsureApplicationAccessInTransaction,
		},
		{
			"legacy_cancelled",
			usagedomain.EnsureApplicationAccessInTransaction,
		},
		{
			"combined_cancelled",
			ensureTransactionalApplicationAccess,
		},
	}

	for _, tc := range checks {
		t.Run(tc.name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			cancel()

			err := tc.check(ctx, &sql.Tx{}, 20)

			if !errors.Is(err, context.Canceled) {
				t.Fatalf("expected context cancellation, got %v", err)
			}
		})
	}
}
