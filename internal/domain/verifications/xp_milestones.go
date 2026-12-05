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

const lifetimeCredentialRewardsReleased = false

func (s *Service) awardLifetimeCredential(
	ctx context.Context,
	request *VerificationRequest,
) {
	if !lifetimeCredentialRewardsReleased ||
		request == nil ||
		!request.IsCurrentlyApproved(time.Now()) {
		return
	}

	awarder, ok := s.xpMilestoneAwarder.(interface {
		AwardVerifiedCredential(
			context.Context,
			reputationdomain.XPActorType,
			uint,
			string,
		) (bool, error)
	})

	if !ok {
		return
	}

	var credential string

	switch request.VerificationType {
	case VerificationTypeID:
		credential = "id"
	case VerificationTypeRightToWork:
		credential = "right_to_work"
	case VerificationTypeDBS:
		credential = "dbs"
	case VerificationTypeUTR:
		credential = "utr"
	case VerificationTypeInsurance:
		credential = "public_liability_insurance"
	default:
		return
	}

	actorType := reputationdomain.XPActorCleaner
	actorID := request.UserID

	if request.CompanyID != nil {
		if request.VerificationType != VerificationTypeInsurance {
			return
		}

		actorType = reputationdomain.XPActorCompany
		actorID = *request.CompanyID
	} else {
		if s.xpUserLookup == nil || actorID == 0 {
			return
		}

		user, err := s.xpUserLookup.GetByID(ctx, actorID)

		if err != nil || user == nil ||
			strings.ToLower(strings.TrimSpace(user.Role)) != "cleaner" {
			return
		}
	}

	if actorID == 0 {
		return
	}

	if _, err := awarder.AwardVerifiedCredential(
		ctx, actorType, actorID, credential,
	); err != nil {
		log.Printf("Lifetime credential reward failed: %v", err)
	}
}
