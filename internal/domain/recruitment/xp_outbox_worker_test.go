package recruitment

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockXPOutboxRepository struct {
	item        *XPOutboxItem
	claimErr    error
	completeErr error
	failErr     error

	claimCalls    int
	completeCalls int
	failCalls     int

	completedItem XPOutboxItem
	failedItem    XPOutboxItem
	failureReason string
}

func (m *mockXPOutboxRepository) ClaimNext(
	ctx context.Context,
	lease time.Duration,
) (*XPOutboxItem, error) {
	m.claimCalls++
	return m.item, m.claimErr
}

func (m *mockXPOutboxRepository) MarkCompleted(
	ctx context.Context,
	item XPOutboxItem,
) error {
	m.completeCalls++
	m.completedItem = item
	return m.completeErr
}

func (m *mockXPOutboxRepository) MarkFailed(
	ctx context.Context,
	item XPOutboxItem,
	reason string,
) error {
	m.failCalls++
	m.failedItem = item
	m.failureReason = reason
	return m.failErr
}

func testXPOutboxItem() *XPOutboxItem {
	return &XPOutboxItem{
		ID:              1,
		HiringOutcomeID: 101,
		HiringCompanyID: 7,
		CandidateID:     80,
		Attempts:        1,
		LockedUntil:     time.Now().Add(time.Minute),
	}
}

func TestXPOutboxWorkerSuccess(t *testing.T) {
	outbox := &mockXPOutboxRepository{
		item: testXPOutboxItem(),
	}
	xp := &mockHiringXPReconciler{}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())
	if err != nil {
		t.Fatal(err)
	}

	if !processed {
		t.Fatal("expected event to be processed")
	}

	if xp.calls != 1 {
		t.Fatalf("expected one XP call, got %d", xp.calls)
	}

	if xp.companyID != 7 || xp.candidateID != 80 {
		t.Fatalf(
			"unexpected XP identifiers: company=%d candidate=%d",
			xp.companyID,
			xp.candidateID,
		)
	}

	if outbox.completeCalls != 1 {
		t.Fatal("expected event completion")
	}

	if outbox.failCalls != 0 {
		t.Fatal("successful event must not be marked failed")
	}

	if outbox.completedItem.ID != 1 {
		t.Fatal("wrong completed event")
	}
}

func TestXPOutboxWorkerNoPendingEvent(t *testing.T) {
	outbox := &mockXPOutboxRepository{}
	xp := &mockHiringXPReconciler{}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())

	if err != nil {
		t.Fatal(err)
	}

	if processed {
		t.Fatal("expected no event to be processed")
	}

	if xp.calls != 0 || outbox.completeCalls != 0 {
		t.Fatal("no event should trigger XP or completion")
	}
}

func TestXPOutboxWorkerReconciliationFailure(t *testing.T) {
	outbox := &mockXPOutboxRepository{
		item: testXPOutboxItem(),
	}

	xpErr := errors.New("XP ledger unavailable")
	xp := &mockHiringXPReconciler{
		err: xpErr,
	}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed {
		t.Fatal("expected claimed event")
	}

	if !errors.Is(err, xpErr) {
		t.Fatalf("expected XP error, got %v", err)
	}

	if outbox.failCalls != 1 {
		t.Fatal("expected failed event to be scheduled for retry")
	}

	if outbox.completeCalls != 0 {
		t.Fatal("failed XP must not mark event completed")
	}

	if outbox.failureReason != xpErr.Error() {
		t.Fatalf("unexpected failure reason: %s", outbox.failureReason)
	}
}

func TestXPOutboxWorkerClaimFailure(t *testing.T) {
	claimErr := errors.New("database unavailable")

	outbox := &mockXPOutboxRepository{
		claimErr: claimErr,
	}
	xp := &mockHiringXPReconciler{}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())

	if processed {
		t.Fatal("nothing should be processed")
	}

	if !errors.Is(err, claimErr) {
		t.Fatalf("expected claim error, got %v", err)
	}

	if xp.calls != 0 {
		t.Fatal("XP must not run after claim failure")
	}
}

func TestXPOutboxWorkerCompletionFailure(t *testing.T) {
	completeErr := errors.New("completion update failed")

	outbox := &mockXPOutboxRepository{
		item:        testXPOutboxItem(),
		completeErr: completeErr,
	}
	xp := &mockHiringXPReconciler{}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed {
		t.Fatal("expected claimed event")
	}

	if !errors.Is(err, completeErr) {
		t.Fatalf("expected completion error, got %v", err)
	}

	if xp.calls != 1 {
		t.Fatal("XP should already have been reconciled")
	}

	if outbox.completeCalls != 1 {
		t.Fatal("completion should have been attempted")
	}

	if outbox.failCalls != 0 {
		t.Fatal("completion failure should not mark XP as failed")
	}
}

func TestXPOutboxWorkerFailureRecordingError(t *testing.T) {
	xpErr := errors.New("XP ledger unavailable")
	markErr := errors.New("failed to update outbox")

	outbox := &mockXPOutboxRepository{
		item:    testXPOutboxItem(),
		failErr: markErr,
	}
	xp := &mockHiringXPReconciler{
		err: xpErr,
	}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed {
		t.Fatal("expected claimed event")
	}

	if !errors.Is(err, xpErr) || !errors.Is(err, markErr) {
		t.Fatalf("expected both errors, got %v", err)
	}
}

func TestXPOutboxWorkerInvalidItem(t *testing.T) {
	outbox := &mockXPOutboxRepository{
		item: &XPOutboxItem{
			ID:       1,
			Attempts: 1,
		},
	}
	xp := &mockHiringXPReconciler{}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	processed, err := worker.ProcessOne(context.Background())

	if !processed {
		t.Fatal("expected claimed event")
	}

	if !errors.Is(err, ErrInvalidXPOutboxItem) {
		t.Fatalf("expected invalid item error, got %v", err)
	}

	if xp.calls != 0 {
		t.Fatal("invalid item must not award XP")
	}
}

func TestXPOutboxWorkerNotConfigured(t *testing.T) {
	worker := NewXPOutboxWorker(nil, nil, time.Minute)

	processed, err := worker.ProcessOne(context.Background())

	if processed {
		t.Fatal("expected no processing")
	}

	if !errors.Is(err, ErrXPOutboxWorkerNotConfigured) {
		t.Fatalf("expected configuration error, got %v", err)
	}
}

func TestXPOutboxWorkerCancelledContext(t *testing.T) {
	outbox := &mockXPOutboxRepository{}
	xp := &mockHiringXPReconciler{}

	worker := NewXPOutboxWorker(
		outbox,
		xp,
		time.Minute,
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	processed, err := worker.ProcessOne(ctx)

	if processed {
		t.Fatal("expected no processing")
	}

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}

	if outbox.claimCalls != 0 {
		t.Fatal("cancelled context must not claim an event")
	}
}
