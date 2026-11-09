package recruitment

import (
	"context"
	"errors"
	"testing"
	"time"
)

type mockHiringConfirmationRepository struct {
	outcome *HiringOutcome
	err     error
	calls   int
}

func (m *mockHiringConfirmationRepository) ConfirmAcceptedHireWithOutbox(
	ctx context.Context,
	applicationID uint,
	companyID uint,
	actorUserID uint,
	employmentType EmploymentType,
) (*HiringOutcome, error) {
	m.calls++

	if m.err != nil {
		return nil, m.err
	}

	return m.outcome, nil
}

type mockHiringXPReconciler struct {
	calls       int
	companyID   uint
	candidateID uint
	err         error
}

func (m *mockHiringXPReconciler) Reconcile(
	ctx context.Context,
	companyID uint,
	candidateID uint,
) error {
	m.calls++
	m.companyID = companyID
	m.candidateID = candidateID
	return m.err
}

func confirmedHiringOutcome() *HiringOutcome {
	now := time.Now().UTC()
	actorID := uint(12)

	return &HiringOutcome{
		ID:              101,
		ApplicationID:   25,
		JobID:           40,
		HiringCompanyID: 7,
		CandidateID:     80,
		EmploymentType:  EmploymentFullTime,
		Status:          StatusConfirmed,
		ConfirmedBy:     &actorID,
		ConfirmedAt:     &now,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}

func TestConfirmHireQueuesXPWithoutReconciling(t *testing.T) {
	repository := &mockHiringConfirmationRepository{
		outcome: confirmedHiringOutcome(),
	}

	xp := &mockHiringXPReconciler{
		err: errors.New("XP service unavailable"),
	}

	service := NewHiringConfirmationService(
		repository,
		xp,
	)

	result, err := service.ConfirmHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if result == nil || result.Outcome == nil {
		t.Fatal("expected confirmed hiring outcome")
	}

	if !result.XPQueued {
		t.Fatal("expected XP event to be queued")
	}

	if result.XPReconciled {
		t.Fatal("XP must not be reported as reconciled")
	}

	if repository.calls != 1 {
		t.Fatalf(
			"expected one repository call, got %d",
			repository.calls,
		)
	}

	if xp.calls != 0 {
		t.Fatal("confirmation must not reconcile XP synchronously")
	}
}

func TestConfirmHireDuplicateDoesNotQueueXP(t *testing.T) {
	repository := &mockHiringConfirmationRepository{
		err: ErrHireNotConfirmable,
	}

	xp := &mockHiringXPReconciler{}

	service := NewHiringConfirmationService(
		repository,
		xp,
	)

	result, err := service.ConfirmHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, ErrHireNotConfirmable) {
		t.Fatalf("expected ErrHireNotConfirmable, got %v", err)
	}

	if result != nil {
		t.Fatal("expected nil result")
	}

	if xp.calls != 0 {
		t.Fatal("duplicate confirmation must not reconcile XP")
	}
}

func TestConfirmHireRepositoryFailure(t *testing.T) {
	expectedErr := errors.New("outbox insert failed")

	repository := &mockHiringConfirmationRepository{
		err: expectedErr,
	}

	service := NewHiringConfirmationService(
		repository,
		nil,
	)

	result, err := service.ConfirmHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}

	if result != nil {
		t.Fatal("failed confirmation must not return success")
	}
}

func TestConfirmHireInvalidInput(t *testing.T) {
	repository := &mockHiringConfirmationRepository{}

	service := NewHiringConfirmationService(
		repository,
		nil,
	)

	tests := []struct {
		name        string
		application uint
		company     uint
		actor       uint
		employment  EmploymentType
	}{
		{"missing application", 0, 7, 12, EmploymentFullTime},
		{"missing company", 25, 0, 12, EmploymentFullTime},
		{"missing actor", 25, 7, 0, EmploymentFullTime},
		{"invalid employment", 25, 7, 12, EmploymentType("temporary")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := service.ConfirmHire(
				context.Background(),
				tt.application,
				tt.company,
				tt.actor,
				tt.employment,
			)

			if !errors.Is(err, ErrInvalidOutcome) {
				t.Fatalf("expected ErrInvalidOutcome, got %v", err)
			}
		})
	}

	if repository.calls != 0 {
		t.Fatal("invalid input must not reach repository")
	}
}

func TestConfirmHireUnconfigured(t *testing.T) {
	service := NewHiringConfirmationService(nil, nil)

	_, err := service.ConfirmHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, ErrConfirmationNotConfigured) {
		t.Fatalf("expected configuration error, got %v", err)
	}
}

func TestConfirmHireRejectsInvalidRepositoryOutcome(t *testing.T) {
	repository := &mockHiringConfirmationRepository{
		outcome: &HiringOutcome{
			ApplicationID:   25,
			JobID:           40,
			HiringCompanyID: 7,
			CandidateID:     80,
			EmploymentType:  EmploymentFullTime,
			Status:          StatusPending,
		},
	}

	service := NewHiringConfirmationService(repository, nil)

	result, err := service.ConfirmHire(
		context.Background(),
		25,
		7,
		12,
		EmploymentFullTime,
	)

	if !errors.Is(err, ErrInvalidOutcome) {
		t.Fatalf("expected ErrInvalidOutcome, got %v", err)
	}

	if result != nil {
		t.Fatal("invalid outcome must not return success")
	}
}
