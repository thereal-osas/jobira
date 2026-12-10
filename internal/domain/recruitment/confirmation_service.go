package recruitment

import (
	"context"
	"errors"
)

var (
	ErrConfirmationNotConfigured = errors.New(
		"recruitment confirmation dependencies are not configured",
	)

	// Retained for compatibility with older callers.
	// XP processing now happens through the durable outbox.
	ErrHiringXPReconciliationFailed = errors.New(
		"hire confirmed but XP reconciliation failed",
	)
)

// HiringConfirmationRepository requires an atomic confirmation
// and outbox insert. Repositories implementing only the older
// ConfirmAcceptedHire method cannot be used here.
type HiringConfirmationRepository interface {
	ConfirmAcceptedHireWithOutbox(
		ctx context.Context,
		applicationID uint,
		companyID uint,
		actorUserID uint,
		employmentType EmploymentType,
	) (*HiringOutcome, error)
}

type HiringXPReconciler interface {
	Reconcile(
		ctx context.Context,
		companyID uint,
		candidateID uint,
	) error
}

type HiringConfirmationService struct {
	repository HiringConfirmationRepository
}

// The second parameter is retained for compatibility.
// XP reconciliation is performed by XPOutboxWorker instead.
func NewHiringConfirmationService(
	repository HiringConfirmationRepository,
	_ HiringXPReconciler,
) *HiringConfirmationService {
	return &HiringConfirmationService{
		repository: repository,
	}
}

type ConfirmHireResult struct {
	Outcome      *HiringOutcome `json:"outcome"`
	XPQueued     bool           `json:"xp_queued"`
	XPReconciled bool           `json:"xp_reconciled"`
}

// ConfirmHire atomically confirms an accepted recruitment
// application and queues its XP reconciliation event.
//
// XPQueued means the event was committed with the outcome.
// XPReconciled remains false until background processing.
func (s *HiringConfirmationService) ConfirmHire(
	ctx context.Context,
	applicationID uint,
	companyID uint,
	actorUserID uint,
	employmentType EmploymentType,
) (*ConfirmHireResult, error) {
	if s == nil || s.repository == nil {
		return nil, ErrConfirmationNotConfigured
	}

	if applicationID == 0 ||
		companyID == 0 ||
		actorUserID == 0 ||
		!IsEligibleEmploymentType(string(employmentType)) {
		return nil, ErrInvalidOutcome
	}

	outcome, err := s.repository.ConfirmAcceptedHireWithOutbox(
		ctx,
		applicationID,
		companyID,
		actorUserID,
		employmentType,
	)
	if err != nil {
		return nil, err
	}

	if outcome == nil || !outcome.EligibleForHiringXP() {
		return nil, ErrInvalidOutcome
	}

	if outcome.ApplicationID != applicationID ||
		outcome.HiringCompanyID != companyID ||
		outcome.ConfirmedBy == nil ||
		*outcome.ConfirmedBy != actorUserID ||
		outcome.EmploymentType != employmentType {
		return nil, ErrInvalidOutcome
	}

	return &ConfirmHireResult{
		Outcome:      outcome,
		XPQueued:     true,
		XPReconciled: false,
	}, nil
}
