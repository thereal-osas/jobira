package bookings

import (
	"context"
	"errors"
	"testing"
)

type mockRateAgreementRepository struct {
	getFn     func(context.Context, uint) (*RateAgreement, error)
	upsertFn  func(context.Context, uint, uint, int, UpsertRateAgreementRequest) (*RateAgreement, error)
	approveFn func(context.Context, uint, uint, int) (*RateAgreement, error)
}

func (m *mockRateAgreementRepository) GetByBookingID(
	ctx context.Context,
	bookingID uint,
) (*RateAgreement, error) {
	if m.getFn == nil {
		panic("unexpected GetByBookingID")
	}
	return m.getFn(ctx, bookingID)
}

func (m *mockRateAgreementRepository) Upsert(
	ctx context.Context,
	bookingID uint,
	userID uint,
	version int,
	req UpsertRateAgreementRequest,
) (*RateAgreement, error) {
	if m.upsertFn == nil {
		panic("unexpected Upsert")
	}
	return m.upsertFn(ctx, bookingID, userID, version, req)
}

func (m *mockRateAgreementRepository) Approve(
	ctx context.Context,
	bookingID uint,
	userID uint,
	version int,
) (*RateAgreement, error) {
	if m.approveFn == nil {
		panic("unexpected Approve")
	}
	return m.approveFn(ctx, bookingID, userID, version)
}

func newRateAgreementTestService(
	status string,
	agreementRepo RateAgreementRepository,
) *Service {
	bookingRepo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    status,
			}, nil
		},
	}

	service := NewService(bookingRepo, nil, nil, nil, nil, nil, nil)
	service.SetRateAgreementRepository(agreementRepo)
	return service
}

func validAgreementRequest() UpsertRateAgreementRequest {
	return UpsertRateAgreementRequest{
		AmountPence:   1500,
		Currency:      "GBP",
		RateType:      RateTypeHourly,
		PaymentMethod: PaymentMethodBankTransfer,
	}
}

func TestRateAgreementService_GetByBookingID_Authorised(t *testing.T) {
	for _, userID := range []uint{20, 30} {
		t.Run("participant", func(t *testing.T) {
			called := false

			repo := &mockRateAgreementRepository{
				getFn: func(_ context.Context, bookingID uint) (*RateAgreement, error) {
					called = true
					if bookingID != 10 {
						t.Fatalf("unexpected booking ID: %d", bookingID)
					}
					return &RateAgreement{
						BookingID: 10,
						Version:   1,
					}, nil
				},
			}

			service := newRateAgreementTestService("pending", repo)

			agreement, err := service.GetRateAgreement(
				context.Background(), 10, userID,
			)

			if err != nil || !called || agreement == nil {
				t.Fatalf("expected authorised agreement, got %+v, %v", agreement, err)
			}
		})
	}
}

func TestRateAgreementService_RejectsUnrelatedUser(t *testing.T) {
	service := newRateAgreementTestService(
		"pending",
		&mockRateAgreementRepository{},
	)

	ctx := context.Background()

	if _, err := service.GetRateAgreement(ctx, 10, 99); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Get: expected forbidden, got %v", err)
	}

	if _, err := service.UpsertRateAgreement(
		ctx, 10, 99, 0, validAgreementRequest(),
	); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Upsert: expected forbidden, got %v", err)
	}

	if _, err := service.ApproveRateAgreement(
		ctx, 10, 99, 1,
	); !errors.Is(err, ErrForbidden) {
		t.Fatalf("Approve: expected forbidden, got %v", err)
	}
}

func TestRateAgreementService_RejectsNonPendingBooking(t *testing.T) {
	for _, status := range []string{
		"confirmed", "in_progress", "completed", "cancelled", "closed",
	} {
		t.Run(status, func(t *testing.T) {
			service := newRateAgreementTestService(
				status,
				&mockRateAgreementRepository{},
			)

			if _, err := service.UpsertRateAgreement(
				context.Background(), 10, 20, 0, validAgreementRequest(),
			); !errors.Is(err, ErrRateAgreementConflict) {
				t.Fatalf("Upsert: expected conflict, got %v", err)
			}

			if _, err := service.ApproveRateAgreement(
				context.Background(), 10, 30, 1,
			); !errors.Is(err, ErrRateAgreementConflict) {
				t.Fatalf("Approve: expected conflict, got %v", err)
			}
		})
	}
}

func TestRateAgreementService_RejectsInvalidVersions(t *testing.T) {
	service := newRateAgreementTestService(
		"pending",
		&mockRateAgreementRepository{},
	)

	if _, err := service.UpsertRateAgreement(
		context.Background(), 10, 20, -1, validAgreementRequest(),
	); !errors.Is(err, ErrInvalidRateAgreement) {
		t.Fatalf("expected invalid version, got %v", err)
	}

	if _, err := service.ApproveRateAgreement(
		context.Background(), 10, 30, 0,
	); !errors.Is(err, ErrInvalidRateAgreement) {
		t.Fatalf("expected invalid approval version, got %v", err)
	}
}

func TestRateAgreementService_UpsertPassesIdentityAndVersion(t *testing.T) {
	repo := &mockRateAgreementRepository{
		upsertFn: func(
			_ context.Context,
			bookingID uint,
			userID uint,
			version int,
			req UpsertRateAgreementRequest,
		) (*RateAgreement, error) {
			if bookingID != 10 || userID != 20 || version != 2 {
				t.Fatal("incorrect booking, user or agreement version")
			}

			if req.AmountPence != 1500 ||
				req.PaymentMethod != PaymentMethodBankTransfer {
				t.Fatal("incorrect agreement details")
			}

			return &RateAgreement{
				BookingID: bookingID,
				Version:   3,
			}, nil
		},
	}

	service := newRateAgreementTestService("pending", repo)

	agreement, err := service.UpsertRateAgreement(
		context.Background(), 10, 20, 2, validAgreementRequest(),
	)

	if err != nil || agreement == nil || agreement.Version != 3 {
		t.Fatalf("unexpected result: %+v, %v", agreement, err)
	}
}

func TestRateAgreementService_ApprovePassesIdentityAndVersion(t *testing.T) {
	repo := &mockRateAgreementRepository{
		approveFn: func(
			_ context.Context,
			bookingID uint,
			userID uint,
			version int,
		) (*RateAgreement, error) {
			if bookingID != 10 || userID != 30 || version != 4 {
				t.Fatal("incorrect approval arguments")
			}

			return &RateAgreement{
				BookingID: bookingID,
				Version:   version,
			}, nil
		},
	}

	service := newRateAgreementTestService("pending", repo)

	agreement, err := service.ApproveRateAgreement(
		context.Background(), 10, 30, 4,
	)

	if err != nil || agreement == nil || agreement.Version != 4 {
		t.Fatalf("unexpected result: %+v, %v", agreement, err)
	}
}

func TestRateAgreementService_PropagatesRepositoryErrors(t *testing.T) {
	ctx := context.Background()

	service := newRateAgreementTestService(
		"pending",
		&mockRateAgreementRepository{
			getFn: func(context.Context, uint) (*RateAgreement, error) {
				return nil, ErrRateAgreementNotFound
			},
			upsertFn: func(
				context.Context, uint, uint, int, UpsertRateAgreementRequest,
			) (*RateAgreement, error) {
				return nil, ErrRateAgreementConflict
			},
			approveFn: func(
				context.Context, uint, uint, int,
			) (*RateAgreement, error) {
				return nil, ErrRateAgreementConflict
			},
		},
	)

	if _, err := service.GetRateAgreement(
		ctx, 10, 20,
	); !errors.Is(err, ErrRateAgreementNotFound) {
		t.Fatalf("expected agreement not found, got %v", err)
	}

	if _, err := service.UpsertRateAgreement(
		ctx, 10, 20, 1, validAgreementRequest(),
	); !errors.Is(err, ErrRateAgreementConflict) {
		t.Fatalf("expected stale-version conflict, got %v", err)
	}

	if _, err := service.ApproveRateAgreement(
		ctx, 10, 30, 1,
	); !errors.Is(err, ErrRateAgreementConflict) {
		t.Fatalf("expected approval conflict, got %v", err)
	}
}
