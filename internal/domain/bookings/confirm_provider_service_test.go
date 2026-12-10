package bookings

import (
	"context"
	"errors"
	"testing"
)

func TestConfirmWithProviderService_SoloCleaner(t *testing.T) {
	ctx := context.Background()
	var confirmed bool

	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			status := "pending"
			if confirmed {
				status = "confirmed"
			}
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    status,
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			id uint,
			companyID *uint,
		) error {
			if id != 10 || companyID != nil {
				t.Fatal("expected solo confirmation without provider company")
			}
			confirmed = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.ConfirmWithProvider(
		ctx, 10, 30, "cleaner", ConfirmBookingRequest{},
	)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if booking == nil || booking.Status != "confirmed" {
		t.Fatalf("expected confirmed booking, got %+v", booking)
	}
}

func TestConfirmWithProviderService_ValidCompany(t *testing.T) {
	ctx := context.Background()
	companyID := uint(25)
	var confirmed bool
	var validated bool

	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			status := "pending"
			if confirmed {
				status = "confirmed"
			}
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    status,
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			providerID *uint,
		) error {
			if !validated {
				t.Fatal("provider company was not validated")
			}
			if providerID == nil || *providerID != companyID {
				t.Fatal("incorrect provider company")
			}
			confirmed = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{
		validateProviderCompanyFn: func(
			_ context.Context,
			id uint,
			cleanerID uint,
		) error {
			if id != companyID || cleanerID != 30 {
				t.Fatal("incorrect company validation arguments")
			}
			validated = true
			return nil
		},
	})

	booking, err := service.ConfirmWithProvider(
		ctx, 10, 30, "cleaner",
		ConfirmBookingRequest{ProviderCompanyID: &companyID},
	)
	if err != nil {
		t.Fatalf("expected success, got %v", err)
	}
	if !validated || !confirmed {
		t.Fatal("expected validation and confirmation")
	}
	if booking == nil || booking.Status != "confirmed" {
		t.Fatal("expected confirmed booking")
	}
}

func TestConfirmWithProviderService_UnrelatedCompany(t *testing.T) {
	companyID := uint(99)
	calledRepository := false

	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    "pending",
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			_ *uint,
		) error {
			calledRepository = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{
		validateProviderCompanyFn: func(
			_ context.Context,
			_ uint,
			_ uint,
		) error {
			return ErrForbidden
		},
	})

	_, err := service.ConfirmWithProvider(
		context.Background(), 10, 30, "cleaner",
		ConfirmBookingRequest{ProviderCompanyID: &companyID},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
	if calledRepository {
		t.Fatal("repository must not confirm an unauthorised company")
	}
}

func TestConfirmWithProviderService_WrongCleaner(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    "pending",
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			_ *uint,
		) error {
			t.Fatal("unauthorised user reached repository")
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	_, err := service.ConfirmWithProvider(
		context.Background(), 10, 20, "client",
		ConfirmBookingRequest{},
	)

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestConfirmWithProviderService_InvalidCompanyID(t *testing.T) {
	companyID := uint(0)

	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    "pending",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	_, err := service.ConfirmWithProvider(
		context.Background(), 10, 30, "cleaner",
		ConfirmBookingRequest{ProviderCompanyID: &companyID},
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestConfirmWithProviderService_AlreadyConfirmed(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    "confirmed",
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			_ *uint,
		) error {
			t.Fatal("already-confirmed booking reached repository")
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	_, err := service.ConfirmWithProvider(
		context.Background(), 10, 30, "cleaner",
		ConfirmBookingRequest{},
	)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestConfirmWithProviderService_DatabaseConflict(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    "pending",
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			_ *uint,
		) error {
			return ErrBookingConflict
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	_, err := service.ConfirmWithProvider(
		context.Background(), 10, 30, "cleaner",
		ConfirmBookingRequest{},
	)

	if !errors.Is(err, ErrBookingConflict) {
		t.Fatalf("expected ErrBookingConflict, got %v", err)
	}
}
