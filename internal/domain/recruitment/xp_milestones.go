package recruitment

import (
	"context"
	"errors"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

var ErrHiringXPNotConfigured = errors.New(
	"hiring XP dependencies are not configured",
)

type HiringXPCounter interface {
	CountConfirmedHires(ctx context.Context, companyID uint) (int, error)
	CountConfirmedHiresForCandidate(ctx context.Context, companyID uint, candidateID uint) (int, error)
}

type HiringXPAwarder interface {
	AwardMilestone(
		ctx context.Context,
		actorType reputationdomain.XPActorType,
		actorID uint,
		event reputationdomain.XPEvent,
	) (bool, error)
}

type HiringXPMilestoneService struct {
	counter HiringXPCounter
	awarder HiringXPAwarder
}

func NewHiringXPMilestoneService(
	counter HiringXPCounter,
	awarder HiringXPAwarder,
) *HiringXPMilestoneService {
	return &HiringXPMilestoneService{
		counter: counter,
		awarder: awarder,
	}
}

// Reconcile awards milestones supported by confirmed hiring records.
//
// This method is safe to retry when the underlying XP ledger
// enforces one award per actor and milestone source key.
func (s *HiringXPMilestoneService) Reconcile(ctx context.Context, companyID uint, candidateID uint) error {
	if companyID == 0 || candidateID == 0 {
		return ErrInvalidOutcome
	}

	if s == nil || s.counter == nil || s.awarder == nil {
		return ErrHiringXPNotConfigured
	}

	totalHires, err := s.counter.CountConfirmedHires(
		ctx,
		companyID,
	)
	if err != nil {
		return err
	}

	if totalHires < 1 {
		return nil
	}

	candidateHires, err := s.counter.CountConfirmedHiresForCandidate(
		ctx,
		companyID,
		candidateID,
	)
	if err != nil {
		return err
	}

	events := []reputationdomain.XPEvent{
		reputationdomain.XPFirstHire,
	}

	if totalHires >= 3 {
		events = append(
			events,
			reputationdomain.XPThreeHires,
		)
	}

	if candidateHires >= 2 {
		events = append(
			events,
			reputationdomain.XPFirstRehire,
		)
	}

	for _, event := range events {
		_, err := s.awarder.AwardMilestone(
			ctx,
			reputationdomain.XPActorCompany,
			companyID,
			event,
		)
		if err != nil {
			return err
		}
	}

	return nil
}
