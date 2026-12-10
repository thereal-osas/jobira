package recruitment

import "context"

type Repository interface {
	Create(ctx context.Context, outcome *HiringOutcome) error
	GetByID(ctx context.Context, id uint) (*HiringOutcome, error)
	CountConfirmedHires(ctx context.Context, companyID uint) (int, error)
	CountConfirmedHiresForCandidate(ctx context.Context, companyID uint, candidateID uint) (int, error)
}
