package jobalerts

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

var ErrJobAlertDispatcherNotConfigured = errors.New(
	"job alert dispatcher is not configured",
)

type JobAlertRecipientSource interface {
	ListActiveForMatching(ctx context.Context) ([]JobAlert, error)
}

type JobAlertJobSource interface {
	GetByID(ctx context.Context, id uint) (*jobs.Job, error)
}

type JobAlertNotificationSender interface {
	CreateOnce(
		ctx context.Context,
		dedupeKey string,
		req notifications.CreateNotificationsRequest,
	) (*notifications.Notification, bool, error)
}

type JobAlertDispatcher struct {
	jobs          JobAlertJobSource
	recipients    JobAlertRecipientSource
	notifications JobAlertNotificationSender
}

func NewJobAlertDispatcher(
	jobSource JobAlertJobSource,
	recipientSource JobAlertRecipientSource,
	notificationSender JobAlertNotificationSender,
) *JobAlertDispatcher {
	return &JobAlertDispatcher{
		jobs:          jobSource,
		recipients:    recipientSource,
		notifications: notificationSender,
	}
}

func (d *JobAlertDispatcher) Dispatch(
	ctx context.Context,
	jobID uint,
) error {
	if d == nil ||
		d.jobs == nil ||
		d.recipients == nil ||
		d.notifications == nil ||
		jobID == 0 {
		return ErrJobAlertDispatcherNotConfigured
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	job, err := d.jobs.GetByID(ctx, jobID)
	if err != nil {
		return fmt.Errorf("load published job %d: %w", jobID, err)
	}

	// Jobs can close between publication and outbox processing.
	if job == nil || job.Status != jobs.StatusOpen {
		return nil
	}

	alerts, err := d.recipients.ListActiveForMatching(ctx)
	if err != nil {
		return fmt.Errorf("load job alert recipients: %w", err)
	}

	// Multiple alerts belonging to the same user must not
	// create multiple notifications for the same job.
	seen := make(map[uint]struct{})

	for _, alert := range alerts {
		if !MatchesJob(alert, *job) {
			continue
		}

		if _, exists := seen[alert.UserID]; exists {
			continue
		}

		seen[alert.UserID] = struct{}{}

		dedupeKey := fmt.Sprintf(
			"job-alert:%d:%d",
			job.ID,
			alert.UserID,
		)

		title := "New cleaning job near you"

		jobTitle := strings.TrimSpace(job.Title)
		if jobTitle == "" {
			jobTitle = "A new cleaning job"
		}

		message := fmt.Sprintf(
			"%s is available in %s.",
			jobTitle,
			strings.TrimSpace(job.Location),
		)

		_, _, err := d.notifications.CreateOnce(
			ctx,
			dedupeKey,
			notifications.CreateNotificationsRequest{
				UserID:  alert.UserID,
				Title:   title,
				Message: message,
				Type:    "job_alert",
			},
		)

		if err != nil {
			return fmt.Errorf(
				"notify user %d about job %d: %w",
				alert.UserID,
				job.ID,
				err,
			)
		}
	}

	return nil
}
