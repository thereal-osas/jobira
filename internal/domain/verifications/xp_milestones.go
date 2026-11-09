package verifications

import (
	"context"
	"log"
	"strings"
	"time"

	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	usersdomain "github.com/rodrigueghenda/jobira/internal/domain/users"
)

type verificationXPMilestoneAwarder interface {
	AwardMilestone(ctx context.Context, actorType reputationdomain.XPActorType,
		actorID uint, event reputationdomain.XPEvent,
	) (bool, error)
}

type VerificationXPUserLookup interface {
	GetByID(ctx context.Context, id uint) (*usersdomain.User, error)
}

func (s *Service) SetXPMilestoneAwarder(
	awarder verificationXPMilestoneAwarder,
) {
	s.xpMilestoneAwarder = awarder
}

func (s *Service) SetXPUserLookup(
	lookup VerificationXPUserLookup,
) {
	s.xpUserLookup = lookup
}

func (s *Service) awardVerificationMilestone(
	ctx context.Context,
	request *VerificationRequest,
) {
	if s.xpMilestoneAwarder == nil || s.xpUserLookup == nil || request == nil {
		return
	}

	if request.UserID == 0 || !request.IsCurrentlyApproved(time.Now()) {
		return
	}

	var event reputationdomain.XPEvent

	switch request.VerificationType {
	case VerificationTypeID:
		event = reputationdomain.XPIdentityVerified

	case VerificationTypeRightToWork:
		event = reputationdomain.XPRightToWorkVerified

	case VerificationTypeDBS:
		event = reputationdomain.XPDBSVerified
	default:
		return
	}

	user, err := s.xpUserLookup.GetByID(
		ctx,
		request.UserID,
	)
	if err != nil {
		log.Printf(
			"verification XP user lookup failed for user %d: %v",
			request.UserID,
			err,
		)
		return
	}

	if user == nil ||
		strings.ToLower(strings.TrimSpace(user.Role)) != "cleaner" {
		return
	}

	_, err = s.xpMilestoneAwarder.AwardMilestone(
		ctx,
		reputationdomain.XPActorCleaner,
		request.UserID,
		event,
	)

	if err != nil {
		log.Printf(
			"XP verifications milestone failed for user %d, type %s: %v",
			request.UserID,
			request.VerificationType,
			err,
		)
	}
}
