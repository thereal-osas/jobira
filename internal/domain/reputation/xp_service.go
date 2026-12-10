package reputation

import (
	"context"
	"errors"
	"fmt"
)

var ErrXPEventActorMismatch = errors.New(
	"XP event is not valid for this actor type",
)

type XPService struct {
	repo XPRepository
}

func NewXPService(repo XPRepository) *XPService {
	return &XPService{repo: repo}
}

func validXPEventForActor(actorType XPActorType, event XPEvent) bool {
	switch actorType {
	case XPActorCleaner:
		switch event {
		case XPProfileCompleted,
			XPPhotoApproved,
			XPIdentityVerified,
			XPRightToWorkVerified,
			XPDBSVerified,
			XPFirstApplication,
			XPThreeApplications,
			XPFirstJob,
			XPTwoJobStreak,
			XPThreeJobStreak,
			XPFirstPositiveReview,
			XPFirstRepeatClient:
			return true
		}

	case XPActorCompany:
		switch event {
		case XPCompanyProfileCompleted,
			XPCompanyVerified,
			XPFirstJobPosted,
			XPFirstHire,
			XPFirstPlacementCompleted,
			XPThreeHires,
			XPFirstRehire:
			return true
		}
	}

	return false
}

// AwardMilestone records a one-time XP milestone.
//
// Call this only after a trusted backend workflow has
// confirmed that the milestone has been achieved.
//
// The source key is generated internally so callers
// cannot change it to claim the same milestone again.
func (s *XPService) AwardMilestone(ctx context.Context, actorType XPActorType, actorID uint, event XPEvent) (bool, error) {
	if !validXPActor(actorType, actorID) {
		return false, ErrInvalidXPActor
	}

	if _, valid := RewardForEvent(event); !valid {
		return false, ErrInvalidXPEvent
	}

	if !validXPEventForActor(actorType, event) {
		return false, ErrXPEventActorMismatch
	}

	sourceKey := fmt.Sprintf(
		"milestone:%s",
		event,
	)

	return s.repo.AwardXP(
		ctx,
		actorType,
		actorID,
		event,
		sourceKey,
	)
}

func (s *XPService) GetProgress(ctx context.Context, actorType XPActorType, actorID uint) (*XPBalance, error) {
	if !validXPActor(actorType, actorID) {
		return nil, ErrInvalidXPActor
	}

	return s.repo.GetXPBalance(
		ctx,
		actorType,
		actorID,
	)
}
