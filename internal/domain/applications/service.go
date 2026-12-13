package applications

import (
	"context"
	"fmt"
	"strings"

	emaildomain "github.com/rodrigueghenda/jobira/internal/domain/email"
	notificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/notifications"
	"github.com/rodrigueghenda/jobira/internal/domain/profiles"
	reputationdomain "github.com/rodrigueghenda/jobira/internal/domain/reputation"
	subscriptionaccess "github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
	usagedomain "github.com/rodrigueghenda/jobira/internal/domain/subscriptions/usage"
)

type TimeLineRecorder interface {
	Record(ctx context.Context, applicationID uint, status string, actorUserID uint, note string) error
}

type VerificationChecker interface {
	HasCurrentVerification(ctx context.Context, userID uint, verificationType string) (bool, error)
}

type XPMilestoneAwarder interface {
	AwardMilestone(ctx context.Context, actorType reputationdomain.XPActorType, actorID uint, event reputationdomain.XPEvent) (bool, error)
}

type Service struct {
	repo                 Repository
	notificationsService *notificationsdomain.Service
	profilesService      *profiles.Service
	usageService         *usagedomain.Service
	emailService         *emaildomain.Service
	subscriptionaccess   *subscriptionaccess.Service
	timelineRecorder     TimeLineRecorder
	VerificationChecker  VerificationChecker
	requireRightToWork   bool
	XPMilestoneAwarder   XPMilestoneAwarder
}

func NewService(repo Repository, notificationsService *notificationsdomain.Service, profilesService *profiles.Service, usageService *usagedomain.Service, emailService *emaildomain.Service, subscriptionAccess *subscriptionaccess.Service) *Service {
	return &Service{
		repo:                 repo,
		notificationsService: notificationsService,
		profilesService:      profilesService,
		usageService:         usageService,
		emailService:         emailService,
		subscriptionaccess:   subscriptionAccess,
	}
}

func (s *Service) SetTimelineRecorder(recorder TimeLineRecorder) {
	s.timelineRecorder = recorder
}

func (s *Service) ConfigureRightToWork(checker VerificationChecker, enforce bool) {
	s.VerificationChecker = checker
	s.requireRightToWork = enforce
}

func (s *Service) SetXPMilestoneAwarder(awarder XPMilestoneAwarder) {
	s.XPMilestoneAwarder = awarder
}

func (s *Service) Apply(ctx context.Context, jobID uint, cleanerID uint, req CreateApplicationRequest) (*Application, error) {
	req.CoverMessage = strings.TrimSpace(req.CoverMessage)

	if jobID == 0 || cleanerID == 0 {
		return nil, ErrInvalidInput
	}

	if req.CoverMessage == "" {
		return nil, ErrInvalidInput
	}

	if req.ProposedRate < 0 {
		return nil, ErrInvalidInput
	}

	clientID, err := s.repo.GetJobClientID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if clientID == cleanerID {
		return nil, ErrCannotApplyToOwnJob
	}

	jobStatus, err := s.repo.GetJobStatus(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if strings.ToLower(strings.TrimSpace(jobStatus)) != "open" {
		return nil, ErrJobNotOpen
	}

	if s.requireRightToWork {
		if s.VerificationChecker == nil {
			return nil, ErrVerificationUnavailable
		}

		verified, err := s.VerificationChecker.HasCurrentVerification(
			ctx,
			cleanerID,
			"right_to_work",
		)
		if err != nil {
			return nil, fmt.Errorf("%w: %w", ErrVerificationUnavailable, err)
		}

		if !verified {
			return nil, ErrRightToWorkRequired
		}
	}

	application := &Application{
		JobID:        jobID,
		CleanerID:    cleanerID,
		CoverMessage: req.CoverMessage,
		ProposedRate: req.ProposedRate,
		Status:       "pending",
	}

	if atomicRepo, ok := s.repo.(*SQLRepository); ok {
		if err := atomicRepo.CreateWithApplicationUsage(
			ctx,
			application,
			ensureTransactionalApplicationAccess,
		); err != nil {
			return nil, err
		}
	} else {
		if err := s.ensureApplicationAccess(ctx, cleanerID); err != nil {
			return nil, err
		}

		// applications is created here
		if err := s.repo.Create(ctx, application); err != nil {
			return nil, err
		}

		if s.timelineRecorder != nil {
			if err := s.timelineRecorder.Record(
				ctx,
				application.ID,
				"pending",
				cleanerID,
				"Application submitted",
			); err != nil {
				return nil, err
			}
		}

		if s.subscriptionaccess != nil {
			if err := s.subscriptionaccess.IncrementApplicationsToday(ctx, cleanerID); err != nil {
				return nil, err
			}
		}

		if s.usageService != nil {
			if err := s.usageService.IncrementApplicationCount(ctx, cleanerID); err != nil {
				return nil, err
			}
		}

	}

	jobTitle, _ := s.repo.GetJobTitle(ctx, jobID)

	if s.notificationsService != nil {
		_, _ = s.notificationsService.Create(ctx, notificationsdomain.CreateNotificationsRequest{
			UserID:  clientID,
			Title:   "New application",
			Message: "A cleaner applied to your job: " + jobTitle,
			Type:    "application",
		})
	}

	if s.emailService != nil {
		clientEmail, err := s.repo.GetUserEmail(ctx, clientID)
		if err == nil && clientEmail != "" {
			_ = s.emailService.Send(ctx, emaildomain.NewApplicationEmail(clientEmail, jobTitle))
		}
	}

	s.awardApplicationMilestones(ctx, cleanerID)

	return application, nil
}

func (s *Service) GetByID(ctx context.Context, id uint, userID uint, role string) (*Application, error) {
	if id == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	foundApplication, err := s.repo.GetByID(ctx, id)
	if err != nil {
		return nil, err
	}

	clientID, err := s.repo.GetJobClientID(
		ctx,
		foundApplication.JobID,
	)
	if err != nil {
		return nil, err
	}

	if role != "admin" &&
		foundApplication.CleanerID != userID &&
		clientID != userID {
		return nil, ErrForbidden
	}

	if role != "admin" &&
		clientID == userID &&
		foundApplication.ViewedAt == nil {

		if err := s.repo.MarkViewed(
			ctx,
			id,
		); err != nil {
			return nil, err
		}

		foundApplication, err = s.repo.GetByID(
			ctx,
			id,
		)
		if err != nil {
			return nil, err
		}
	}

	return foundApplication, nil
}

func (s *Service) ListByJobID(ctx context.Context, jobID uint, userID uint, role string) ([]Application, error) {
	if jobID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	clientID, err := s.repo.GetJobClientID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if role != "admin" && clientID != userID {
		return nil, ErrForbidden
	}

	applications, err := s.repo.ListByJobID(ctx, jobID)
	if err != nil {
		return nil, err
	}

	if s.VerificationChecker == nil {
		return applications, nil
	}

	verifiedByCleaner := make(map[uint]bool)

	for i := range applications {
		cleanerID := applications[i].CleanerID

		verified, exists := verifiedByCleaner[cleanerID]
		if !exists {
			verified, err = s.VerificationChecker.HasCurrentVerification(
				ctx, cleanerID, "right_to_work",
			)
			if err != nil {
				return nil, err
			}
			verifiedByCleaner[cleanerID] = verified
		}

		value := verified
		applications[i].RightToWorkVerified = &value
	}

	return applications, nil
}

func (s *Service) ListMine(ctx context.Context, cleanerID uint) ([]Application, error) {
	if cleanerID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.ListByCleanerID(ctx, cleanerID)
}

func (s *Service) Withdraw(ctx context.Context, applicationID uint, cleanerID uint) (*Application, error) {
	if applicationID == 0 || cleanerID == 0 {
		return nil, ErrInvalidInput
	}

	foundApplication, err := s.repo.GetByID(ctx, applicationID)
	if err != nil {
		return nil, err
	}

	if foundApplication.CleanerID != cleanerID {
		return nil, ErrForbidden
	}

	if !canWithdrawApplication(foundApplication.Status) {
		return nil, ErrApplicationCannotBeWithdrawn
	}

	clientID, err := s.repo.GetJobClientID(ctx, foundApplication.JobID)
	if err != nil {
		return nil, err
	}

	if err := s.repo.UpdateStatus(
		ctx,
		applicationID,
		"withdrawn",
	); err != nil {
		return nil, err
	}

	if s.timelineRecorder != nil {
		if err := s.timelineRecorder.Record(
			ctx,
			applicationID,
			"withdrawn",
			cleanerID,
			"Application withdrawn",
		); err != nil {
			return nil, err
		}
	}

	jobTitle, _ := s.repo.GetJobTitle(ctx, foundApplication.JobID)

	if s.notificationsService != nil {
		message := "A cleaner withdrew their application"

		if jobTitle != "" {
			message += " from your job: " + jobTitle
		}

		_, _ = s.notificationsService.Create(
			ctx,
			notificationsdomain.CreateNotificationsRequest{
				UserID:  clientID,
				Title:   "Application withdrawn",
				Message: message,
				Type:    "application_status",
			},
		)
	}

	updatedApplication, err := s.repo.GetByID(ctx, applicationID)
	if err != nil {
		return nil, err
	}

	return updatedApplication, nil
}

func canWithdrawApplication(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "pending", "shortlisted", "invited":
		return true
	default:
		return false
	}
}

func (s *Service) UpdateStatus(
	ctx context.Context,
	applicationID uint,
	userID uint,
	role string,
	req UpdateApplicationStatusRequest,
) (*Application, error) {
	req.Status = strings.TrimSpace(req.Status)

	if applicationID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	if !isAllowedStatus(req.Status) {
		return nil, ErrInvalidApplicationStatus
	}

	foundApplication, err := s.repo.GetByID(ctx, applicationID)
	if err != nil {
		return nil, err
	}

	if !canTransitionApplicationStatus(foundApplication.Status, req.Status) {
		return nil, ErrInvalidApplicationTransition
	}

	clientID, err := s.repo.GetJobClientID(ctx, foundApplication.JobID)
	if err != nil {
		return nil, err
	}

	if role != "admin" && clientID != userID {
		return nil, ErrForbidden
	}

	if s.profilesService != nil {
		if req.Status == "completed" &&
			foundApplication.Status != "completed" {
			if err := s.profilesService.IncrementJobsCompleted(
				ctx,
				foundApplication.CleanerID,
			); err != nil {
				return nil, err
			}
		}

		if req.Status == "cancelled" &&
			foundApplication.Status != "cancelled" &&
			foundApplication.Status != "completed" {
			if err := s.profilesService.IncrementJobsCancelled(
				ctx,
				foundApplication.CleanerID,
			); err != nil {
				return nil, err
			}
		}
	}

	if err := s.repo.UpdateStatus(
		ctx,
		applicationID,
		req.Status,
	); err != nil {
		return nil, err
	}

	if s.timelineRecorder != nil &&
		foundApplication.Status != req.Status {

		if err := s.timelineRecorder.Record(
			ctx,
			applicationID,
			req.Status,
			userID,
			statusTimeLineNote(req.Status),
		); err != nil {
			return nil, err
		}
	}

	if s.notificationsService != nil {
		_, _ = s.notificationsService.Create(
			ctx,
			notificationsdomain.CreateNotificationsRequest{
				UserID:  foundApplication.CleanerID,
				Title:   "Application update",
				Message: "Your application status was updated to: " + req.Status,
				Type:    "application_status",
			},
		)
	}

	updatedApplication, err := s.repo.GetByID(ctx, applicationID)
	if err != nil {
		return nil, err
	}

	return updatedApplication, nil
}

func canTransitionApplicationStatus(currentStatus, newStatus string) bool {
	currentStatus = strings.ToLower(strings.TrimSpace(currentStatus))
	newStatus = strings.ToLower(strings.TrimSpace(newStatus))

	if currentStatus == newStatus {
		return true
	}

	switch currentStatus {
	case "pending":
		switch newStatus {
		case "shortlisted", "invited", "accepted", "rejected":
			return true
		}

	case "shortlisted":
		switch newStatus {
		case "pending", "invited", "accepted", "rejected":
			return true
		}

	case "invited":
		switch newStatus {
		case "pending", "shortlisted", "accepted", "rejected":
			return true
		}

	case "accepted":
		return newStatus == "cancelled"

	case "rejected", "completed", "cancelled", "withdrawn":
		return false
	}

	return false
}

func isAllowedStatus(status string) bool {
	if status == "pending" {
		return true
	}

	if status == "shortlisted" {
		return true
	}

	if status == "invited" {
		return true
	}

	if status == "accepted" {
		return true
	}

	if status == "rejected" {
		return true
	}

	if status == "completed" {
		return true
	}

	if status == "cancelled" {
		return true
	}

	return false
}

func statusTimeLineNote(status string) string {
	switch status {
	case "pending":
		return "Application pending"
	case "shortlisted":
		return "Application shortlisted"
	case "invited":
		return "Cleaner invited"
	case "accepted":
		return "Application accepted"
	case "rejected":
		return "Application rejected"
	case "completed":
		return "Job completed"
	case "cancelled":
		return "Application cancelled"
	default:
		return ""

	}
}
