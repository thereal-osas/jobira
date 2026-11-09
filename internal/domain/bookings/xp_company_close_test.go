package bookings

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func TestClose_CompanyXPAfterSuccessfulTransaction(t *testing.T) {
	ctx := context.Background()

	companyID := uint(25)
	committed := false
	awardedBeforeCommit := false

	booking := &Booking{
		ID:                10,
		JobID:             20,
		ClientID:          30,
		CleanerID:         40,
		Status:            "completed",
		ProviderCompanyID: &companyID,
	}

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return booking, nil
		},
		closeWithTransactionFn: func(
			ctx context.Context,
			tx CloseBookingTransaction,
		) error {
			committed = true
			booking.Status = "closed"
			return nil
		},
	}

	awarder := &mockBookingXPAwarder{}

	counter := &mockCompanyPlacementCounter{
		count: 1,
	}

	service := NewService(
		repo,
		nil, nil, nil, nil, nil, nil,
	)

	service.SetXPMilestoneAwarder(awarder, nil)
	service.SetCompanyPlacementCounter(counter)

	_, err := service.Close(
		ctx,
		10,
		30,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Excellent cleaning service",
		},
	)

	if err != nil {
		t.Fatalf("unexpected close error: %v", err)
	}

	if !committed {
		t.Fatal("expected booking closure transaction")
	}

	if counter.calls != 1 {
		t.Fatalf("expected company counter once, got %d", counter.calls)
	}

	if awarder.calls != 1 {
		t.Fatalf("expected one company XP award, got %d", awarder.calls)
	}

	if awarder.actorType != reputationdomain.XPActorCompany {
		t.Fatal("expected company XP actor")
	}

	if awarder.actorID != companyID {
		t.Fatalf("expected company %d, got %d", companyID, awarder.actorID)
	}

	if awarder.event != reputationdomain.XPFirstPlacementCompleted {
		t.Fatalf("unexpected event: %s", awarder.event)
	}

	if awardedBeforeCommit {
		t.Fatal("XP was awarded before transaction commit")
	}
}

func TestClose_NoCompanyXPWhenTransactionFails(t *testing.T) {
	ctx := context.Background()

	companyID := uint(25)
	expected := errors.New("transaction failed")

	booking := &Booking{
		ID:                10,
		JobID:             20,
		ClientID:          30,
		CleanerID:         40,
		Status:            "completed",
		ProviderCompanyID: &companyID,
	}

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return booking, nil
		},
		closeWithTransactionFn: func(
			ctx context.Context,
			tx CloseBookingTransaction,
		) error {
			return expected
		},
	}

	awarder := &mockBookingXPAwarder{}
	counter := &mockCompanyPlacementCounter{count: 1}

	service := NewService(
		repo,
		nil, nil, nil, nil, nil, nil,
	)

	service.SetXPMilestoneAwarder(awarder, nil)
	service.SetCompanyPlacementCounter(counter)

	_, err := service.Close(
		ctx,
		10,
		30,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Completed",
		},
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected transaction failure, got %v", err)
	}

	if awarder.calls != 0 {
		t.Fatalf("expected no XP award, got %d", awarder.calls)
	}

	if counter.calls != 0 {
		t.Fatalf("expected no counter calls, got %d", counter.calls)
	}
}

func TestClose_SoloCleanerDoesNotAwardCompanyXP(t *testing.T) {
	ctx := context.Background()

	booking := &Booking{
		ID:        10,
		JobID:     20,
		ClientID:  30,
		CleanerID: 40,
		Status:    "completed",
	}

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return booking, nil
		},
		closeWithTransactionFn: func(
			ctx context.Context,
			tx CloseBookingTransaction,
		) error {
			booking.Status = "closed"
			return nil
		},
	}

	awarder := &mockBookingXPAwarder{}
	counter := &mockCompanyPlacementCounter{count: 1}

	service := NewService(
		repo,
		nil, nil, nil, nil, nil, nil,
	)

	service.SetXPMilestoneAwarder(awarder, nil)
	service.SetCompanyPlacementCounter(counter)

	_, err := service.Close(
		ctx,
		10,
		30,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Completed",
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if awarder.calls != 0 {
		t.Fatalf("expected no company XP, got %d", awarder.calls)
	}

	if counter.calls != 0 {
		t.Fatalf("expected no company count, got %d", counter.calls)
	}
}
