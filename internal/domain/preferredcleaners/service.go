package preferredcleaners

import (
	"context"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
)

type BlockChecker interface {
	IsBlocked(
		ctx context.Context,
		clientID uint,
		cleanerID uint,
	) (bool, error)
}

type ReputationChecker interface {
	GetByCleanerID(
		ctx context.Context,
		cleanerID uint,
	) (*reputationdomain.CleanerReputation, error)
}

type Service struct {
	repo              Repository
	blockChecker      BlockChecker
	ReputationChecker ReputationChecker
}

func NewService(
	repo Repository,
	blockChecker BlockChecker,

) *Service {
	return &Service{
		repo:         repo,
		blockChecker: blockChecker,
	}
}

func (s *Service) SetReputationChecker(
	reputationChecker ReputationChecker,
) {
	s.ReputationChecker = reputationChecker
}

func (s *Service) Create(ctx context.Context, clientID uint, req CreatePreferredCleanerRequest) (*PreferredCleaners, error) {
	if clientID == 0 || req.CleanerID == 0 {
		return nil, ErrInvalidInput
	}

	if clientID == req.CleanerID {
		return nil, ErrInvalidInput
	}

	if s.blockChecker != nil {
		blocked, err := s.blockChecker.IsBlocked(ctx, clientID, req.CleanerID)
		if err != nil {
			return nil, err
		}

		if blocked {
			return nil, ErrCleanerBlocked
		}
	}

	exists, err := s.repo.Exists(ctx, clientID, req.CleanerID)
	if err != nil {
		return nil, err
	}

	if exists {
		return nil, ErrAlreadyPreferred
	}

	preferred := &PreferredCleaners{
		ClientID:  clientID,
		CleanerID: req.CleanerID,
	}

	if err := s.repo.Create(ctx, preferred); err != nil {
		return nil, err
	}

	return preferred, nil
}

func (s *Service) ListMine(
	ctx context.Context,
	clientID uint,
) ([]PreferredCleanerSummary, error) {
	if clientID == 0 {
		return nil, ErrInvalidInput
	}

	cleaners, err := s.repo.ListByClientID(ctx, clientID)
	if err != nil {
		return nil, err
	}

	if s.ReputationChecker == nil {
		return cleaners, nil
	}

	for i := range cleaners {
		reputation, err := s.ReputationChecker.GetByCleanerID(
			ctx,
			cleaners[i].CleanerID,
		)
		if err != nil {
			return nil, err
		}

		cleaners[i].JobsCompleted = reputation.CompletedJobs
		cleaners[i].ReliabilityScore = reputation.ReliabilityScore
		cleaners[i].Badge = reputation.Badge
	}

	return cleaners, nil
}

func (s *Service) Remove(ctx context.Context, clientID uint, cleanerID uint) error {
	if clientID == 0 || cleanerID == 0 {
		return ErrInvalidInput
	}

	return s.repo.Delete(ctx, clientID, cleanerID)
}
