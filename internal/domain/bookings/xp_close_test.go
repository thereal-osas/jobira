package bookings

import (
	"context"
	"errors"
	"testing"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

func TestClose_XPAwardedAfterSuccessfulTransaction(t *testing.T) {
	ctx := context.Background()

	transactionCommitted := false
	awardCalled := false

	repo := &mockRepository{
		getByIDFn: func(
			ctx context.Context,
			id uint,
		) (*Booking, error) {
			status := "completed"
			if transactionCommitted {
				status = "closed"
			}

			return &Booking{
				ID:        10,
				JobID:     20,
				ClientID:  30,
				CleanerID: 40,
				Status:    status,
			}, nil
		},
		closeWithTransactionFn: func(
			ctx context.Context,
			tx CloseBookingTransaction,
		) error {
			if awardCalled {
				t.Fatal("XP awarded before booking transaction")
			}

			transactionCommitted = true
			return nil
		},
	}

	awarder := &mockBookingXPAwarder{}
	counter := &mockConfirmedBookingCounter{count: 1}

	service := NewService(
		repo, nil, nil, nil, nil, nil, nil,
	)
	service.SetXPMilestoneAwarder(awarder, counter)

	_, err := service.Close(
		ctx,
		10,
		30,
		"client",
		CloseBookingRequest{
			ClientRating:         5,
			ClosureComment:       "Excellent cleaning service",
			ClientWouldHireAgain: true,
		},
	)

	if err != nil {
		t.Fatalf("unexpected close error: %v", err)
	}

	if !transactionCommitted {
		t.Fatal("expected booking transaction to commit")
	}

	if awarder.calls != 2 {
		t.Fatalf("expected two XP awards, got %d", awarder.calls)
	}

	expectedEvents := []reputationdomain.XPEvent{
		reputationdomain.XPFirstJob,
		reputationdomain.XPFirstPositiveReview,
	}

	for i, expected := range expectedEvents {
		if awarder.events[i] != expected {
			t.Fatalf(
				"expected XP event %s, got %s",
				expected,
				awarder.events[i],
			)
		}
	}

	if awarder.actorID != 40 {
		t.Fatalf("expected cleaner 40, got %d", awarder.actorID)
	}
}

func TestClose_NoXPWhenTransactionFails(t *testing.T) {
	ctx := context.Background()

	repo := &mockRepository{
		getByIDFn: func(
			ctx context.Context,
			id uint,
		) (*Booking, error) {
			return &Booking{
				ID:        10,
				JobID:     20,
				ClientID:  30,
				CleanerID: 40,
				Status:    "completed",
			}, nil
		},
		closeWithTransactionFn: func(
			ctx context.Context,
			tx CloseBookingTransaction,
		) error {
			return errors.New("transaction failed")
		},
	}

	awarder := &mockBookingXPAwarder{}
	counter := &mockConfirmedBookingCounter{count: 1}

	service := NewService(
		repo, nil, nil, nil, nil, nil, nil,
	)
	service.SetXPMilestoneAwarder(awarder, counter)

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

	if err == nil {
		t.Fatal("expected transaction error")
	}

	if awarder.calls != 0 {
		t.Fatal("XP must not be awarded after failed transaction")
	}

	if counter.calls != 0 {
		t.Fatal("XP counter must not run after failed transaction")
	}
}

func TestClose_NoXPWhenBookingNotCompleted(t *testing.T) {
	ctx := context.Background()

	repo := &mockRepository{
		getByIDFn: func(
			ctx context.Context,
			id uint,
		) (*Booking, error) {
			return &Booking{
				ID:        10,
				JobID:     20,
				ClientID:  30,
				CleanerID: 40,
				Status:    "confirmed",
			}, nil
		},
	}

	awarder := &mockBookingXPAwarder{}
	counter := &mockConfirmedBookingCounter{count: 1}

	service := NewService(
		repo, nil, nil, nil, nil, nil, nil,
	)
	service.SetXPMilestoneAwarder(awarder, counter)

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

	if err == nil {
		t.Fatal("expected invalid booking status error")
	}

	if awarder.calls != 0 {
		t.Fatal("XP must not be awarded for uncompleted booking")
	}
}
