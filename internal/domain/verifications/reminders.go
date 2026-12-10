package verifications

import (
	"context"
	"fmt"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

type expiringRightToWorkRepository interface {
	ListExpiringRightToWork(ctx context.Context, now time.Time, within time.Duration) ([]VerificationRequest, error)
}

type reminderNotificationService interface {
	CreateOnce(ctx context.Context, dedupeKey string, req notifications.CreateNotificationsRequest) (*notifications.Notification, bool, error)
}

type RightToWorkReminderService struct {
	repo          Repository
	notifications reminderNotificationService
}

func NewRightToWorkReminderService(repo Repository, notificationService reminderNotificationService) *RightToWorkReminderService {
	return &RightToWorkReminderService{
		repo:          repo,
		notifications: notificationService,
	}
}

func (s *RightToWorkReminderService) Run(ctx context.Context, now time.Time) (int, error) {
	expiringRepo, ok := s.repo.(expiringRightToWorkRepository)
	if !ok {
		return 0, fmt.Errorf("repository does not support expiring right-to-work queries")
	}

	if s.notifications == nil {
		return 0, fmt.Errorf("notification service is not configured")
	}

	requests, err := expiringRepo.ListExpiringRightToWork(
		ctx,
		now,
		60*24*time.Hour,
	)
	if err != nil {
		return 0, err
	}

	sent := 0

	for _, request := range requests {
		days := request.ReverificationReminderDays(now)
		if days == 0 {
			continue
		}

		// Skip an older veirfication if the cleaner already
		// has a newer, currently approved right-to-work record.
		userRequests, err := s.repo.ListByUserID(ctx, request.UserID)
		if err != nil {
			return sent, err
		}

		superseded := false

		for _, other := range userRequests {
			if other.ID == request.ID ||
				!other.IsCurrentlyApproved(now) {
				continue
			}

			// Another approved verification covers the upcoming expiry.
			// A nil expiry means no scheduled expiry is recorded.
			if other.ExpiredAt == nil ||
				(request.ExpiredAt != nil &&
					other.ExpiredAt.After(*request.ExpiredAt)) {
				superseded = true
				break
			}
		}

		if superseded {
			continue
		}

		key := fmt.Sprintf(
			"right_to_work:%d:%s:%d",
			request.ID,
			request.ExpiredAt.UTC().Format("2006-01-02"),
			days,
		)

		_, created, err := s.notifications.CreateOnce(
			ctx,
			key,
			notifications.CreateNotificationsRequest{
				UserID: request.UserID,
				Title:  "Right-to-work verification expiring",
				Message: fmt.Sprintf(
					"Your right-to-work verification is approaching its expiry date. Please update your evidence before %s if required.",
					request.ExpiredAt.Format("2 january 2006"),
				),
				Type: "right_to_work_expiry",
			},
		)
		if err != nil {
			return sent, err
		}

		if created {
			sent++
		}
	}

	return sent, nil
}
