package subscriptionaccess

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
)

func TestRepeatBookingTransactionalEntitlementSecurity(t *testing.T) {
	ctx := context.Background()
	dbFailure := errors.New("simulated database failure")

	userQuery := `SELECT id FROM users WHERE id = \$1 AND account_status = 'active' FOR SHARE`

	paidQuery := `SELECT sp\.id FROM user_subscriptions us.*JOIN users account_holder.*account_holder\.account_status = 'active'.*sp\.role_type = account_holder\.role.*sp\.plan_type = account_holder\.account_family.*subscription_tier IN.*FOR SHARE OF us, sp`

	t.Run("nil_transaction_rejected", func(t *testing.T) {
		allowed, err := CanUseRepeatBookingInTransaction(ctx, nil, 10)

		if allowed || !errors.Is(err, ErrInvalidInput) {
			t.Fatalf("expected invalid input, got %v, %v", allowed, err)
		}
	})

	cases := []struct {
		name        string
		userID      uint
		cancelled   bool
		userErr     error
		paidErr     error
		promoErr    error
		wantAllowed bool
		wantErr     error
	}{
		{
			name:    "zero_account_rejected",
			wantErr: ErrInvalidInput,
		},
		{
			name:      "cancelled_context_rejected",
			userID:    10,
			cancelled: true,
			wantErr:   context.Canceled,
		},
		{
			name:    "inactive_account_denied",
			userID:  10,
			userErr: sql.ErrNoRows,
		},
		{
			name:    "account_lookup_failure",
			userID:  10,
			userErr: dbFailure,
			wantErr: dbFailure,
		},
		{
			name:        "matching_paid_entitlement_allowed",
			userID:      10,
			wantAllowed: true,
		},
		{
			name:    "paid_entitlement_lookup_failure",
			userID:  10,
			paidErr: dbFailure,
			wantErr: dbFailure,
		},
		{
			name:     "no_matching_plan_or_promotion",
			userID:   10,
			paidErr:  sql.ErrNoRows,
			promoErr: sql.ErrNoRows,
		},
		{
			name:     "promotional_lookup_failure",
			userID:   10,
			paidErr:  sql.ErrNoRows,
			promoErr: dbFailure,
			wantErr:  dbFailure,
		},
		{
			name:        "different_account_matching_paid_entitlement",
			userID:      99,
			wantAllowed: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			db, mock, err := sqlmock.New()
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()

			mock.ExpectBegin()

			tx, err := db.BeginTx(ctx, nil)
			if err != nil {
				t.Fatal(err)
			}

			callCtx := ctx

			if tc.cancelled {
				cancelledCtx, cancel := context.WithCancel(ctx)
				cancel()
				callCtx = cancelledCtx
			}

			if tc.userID != 0 && !tc.cancelled {
				user := mock.ExpectQuery(userQuery).
					WithArgs(tc.userID)

				if tc.userErr != nil {
					user.WillReturnError(tc.userErr)
				} else {
					user.WillReturnRows(
						sqlmock.NewRows([]string{"id"}).
							AddRow(tc.userID),
					)

					paid := mock.ExpectQuery(paidQuery).
						WithArgs(tc.userID)

					if tc.paidErr == nil {
						paid.WillReturnRows(
							sqlmock.NewRows([]string{"id"}).
								AddRow(33),
						)
					} else {
						paid.WillReturnError(tc.paidErr)
					}

					if errors.Is(tc.paidErr, sql.ErrNoRows) {
						mock.ExpectQuery(`launch_grace_enabled`).
							WillReturnError(tc.promoErr)
					}
				}
			}

			mock.ExpectRollback()

			allowed, gotErr := CanUseRepeatBookingInTransaction(
				callCtx, tx, tc.userID,
			)

			if allowed != tc.wantAllowed {
				t.Errorf("expected allowed=%v, got %v",
					tc.wantAllowed, allowed)
			}

			if !errors.Is(gotErr, tc.wantErr) {
				t.Errorf("expected error %v, got %v",
					tc.wantErr, gotErr)
			}

			if err := tx.Rollback(); err != nil {
				t.Fatal(err)
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatal(err)
			}
		})
	}
}
