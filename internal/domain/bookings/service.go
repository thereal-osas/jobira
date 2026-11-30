package bookings

import (
	"context"
	"log"
	"strconv"
	"strings"
	"time"

	bookingtimelinedomain "github.com/rodrigueghenda/jobira/internal/domain/bookingtimeline"
	emaildomain "github.com/rodrigueghenda/jobira/internal/domain/email"
	favoritesdomain "github.com/rodrigueghenda/jobira/internal/domain/favorites"
	notificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/notifications"
	preferredcleanersdomain "github.com/rodrigueghenda/jobira/internal/domain/preferredcleaners"
	reviewsdomain "github.com/rodrigueghenda/jobira/internal/domain/reviews"
)

const (
	noShowGracePeriod      = 15 * time.Minute
	bookingReminderHorizon = 24 * time.Hour
	bookingReminder2h      = 2 * time.Hour
)

type AvailabilityChecker interface {
	ValidateBookingSlot(
		ctx context.Context,
		cleanerID uint,
		startAt time.Time,
		endAt time.Time,
	) error

	BookingBufferMinutes(
		ctx context.Context,
		cleanerID uint,
	) (int, error)
}

type Service struct {
	recurringBookingRepo      RecurringBookingRepository
	recurringCancellationRepo RecurringBookingCancellationRepository
	repo                      Repository
	emailService              *emaildomain.Service
	reviewsService            *reviewsdomain.Service
	favoritesService          *favoritesdomain.Service
	preferredCleanersService  *preferredcleanersdomain.Service
	bookingTimeLineService    *bookingtimelinedomain.Service
	notificationsService      *notificationsdomain.Service
	availabilityChecker       AvailabilityChecker
	rateAgreementRepo         RateAgreementRepository
	xpMilestoneAwarder        BookingXPMilestoneAwarder
	confirmedBookingCounter   ConfirmedBookingCounter
	RepeatClientCounter       RepeatClientCounter
	companyAttribution        BookingCompanyAttribution
	bookingPropertyAuthorizer BookingPropertyAuthorizer
	hiringCompanyAuthorizer   HiringCompanyAuthorizer
	companyPlacementCounter   CompanyPlacementCounter
	reputationRefresher       func(ctx context.Context, cleanerID uint) error
}

type BookingCompanyAttribution interface {
	GetHiringCompanyID(ctx context.Context, jobID uint, clientID uint) (*uint, error)
	GetJobAttribution(ctx context.Context, jobID uint, clientID uint, authorizer BookingPropertyAuthorizer) (*BookingJobAttribution, error)
	ValidateProviderCompany(ctx context.Context, companyID uint, cleanerID uint) error
}

func NewService(repo Repository, emailService *emaildomain.Service, reviewsService *reviewsdomain.Service, favoritesService *favoritesdomain.Service, preferredCleanersService *preferredcleanersdomain.Service, bookingTimeLineService *bookingtimelinedomain.Service, notificationsService *notificationsdomain.Service) *Service {
	return &Service{
		repo:                     repo,
		emailService:             emailService,
		reviewsService:           reviewsService,
		favoritesService:         favoritesService,
		preferredCleanersService: preferredCleanersService,
		bookingTimeLineService:   bookingTimeLineService,
		notificationsService:     notificationsService,
	}
}

func (s *Service) SetBookingPropertyAuthorizer(
	authorizer BookingPropertyAuthorizer,
) {
	s.bookingPropertyAuthorizer = authorizer
}

func (s *Service) SetCompanyAttribution(
	attribution BookingCompanyAttribution,
) {
	s.companyAttribution = attribution
}

func (s *Service) SetRateAgreementRepository(
	repo RateAgreementRepository,
) {
	s.rateAgreementRepo = repo
}
func (s *Service) SetAvailabilityChecker(
	checker AvailabilityChecker,
) {
	s.availabilityChecker = checker
}

func (s *Service) SetReputationRefresher(refresher func(ctx context.Context, cleanerID uint) error,
) {
	s.reputationRefresher = refresher
}

func (s *Service) Create(ctx context.Context, clientID uint, req CreateBookingRequest) (*Booking, error) {
	if clientID == 0 ||
		req.JobID == 0 ||
		req.CleanerID == 0 {
		return nil, ErrInvalidInput
	}

	rawStart := strings.TrimSpace(
		req.ScheduledAt,
	)

	rawEnd := strings.TrimSpace(
		req.ScheduledEndAt,
	)

	var scheduledAt *time.Time
	var scheduledEndAt *time.Time

	if (rawStart == "") != (rawEnd == "") {
		return nil, ErrInvalidInput
	}

	if rawStart != "" {
		parsedStart, err := time.Parse(
			time.RFC3339,
			rawStart,
		)
		if err != nil {
			return nil, ErrInvalidInput
		}

		parsedEnd, err := time.Parse(
			time.RFC3339,
			rawEnd,
		)
		if err != nil {
			return nil, ErrInvalidInput
		}

		if !parsedEnd.After(parsedStart) {
			return nil, ErrInvalidInput
		}

		if parsedStart.Before(time.Now()) {
			return nil, ErrInvalidInput
		}

		scheduledAt = &parsedStart
		scheduledEndAt = &parsedEnd
	}

	if s.companyAttribution == nil {
		return nil, ErrInvalidInput
	}

	attribution, err := s.companyAttribution.GetJobAttribution(
		ctx,
		req.JobID,
		clientID,
		s.bookingPropertyAuthorizer,
	)
	if err != nil {
		return nil, err
	}

	if attribution == nil {
		return nil, ErrInvalidInput
	}

	if err := s.authorizeHiringCompany(
		ctx,
		clientID,
		attribution.HiringCompanyID,
	); err != nil {
		return nil, err
	}

	if req.ProviderCompanyID != nil {
		if *req.ProviderCompanyID == 0 {
			return nil, ErrInvalidInput
		}

		if err := s.companyAttribution.ValidateProviderCompany(
			ctx,
			*req.ProviderCompanyID,
			req.CleanerID,
		); err != nil {
			return nil, err
		}
	}

	if scheduledAt != nil {
		parsedStart := *scheduledAt
		parsedEnd := *scheduledEndAt

		conflictStart := parsedStart
		conflictEnd := parsedEnd

		if s.availabilityChecker != nil {
			bufferMinutes, err := s.availabilityChecker.BookingBufferMinutes(
				ctx,
				req.CleanerID,
			)
			if err != nil {
				return nil, err
			}

			if bufferMinutes > 0 {
				bufferDuration := time.Duration(
					bufferMinutes,
				) * time.Minute

				conflictStart = conflictStart.Add(
					-bufferDuration,
				)

				conflictEnd = conflictEnd.Add(
					bufferDuration,
				)
			}
		}

		conflict, err := s.repo.HasScheduleConflict(
			ctx,
			req.CleanerID,
			conflictStart,
			conflictEnd,
			0,
		)
		if err != nil {
			return nil, err
		}

		if conflict {
			return nil, ErrBookingConflict
		}

		if s.availabilityChecker != nil {
			if err := s.availabilityChecker.ValidateBookingSlot(
				ctx,
				req.CleanerID,
				parsedStart,
				parsedEnd,
			); err != nil {
				return nil, err
			}
		}

	}

	booking := &Booking{
		JobID:             req.JobID,
		ApplicationID:     req.ApplicationID,
		ClientID:          clientID,
		CleanerID:         req.CleanerID,
		HiringCompanyID:   attribution.HiringCompanyID,
		PropertyID:        attribution.PropertyID,
		ProviderCompanyID: nil,
		Status:            "pending",
		ScheduledAt:       scheduledAt,
		ScheduledEndAt:    scheduledEndAt,
	}

	if scheduledAt != nil {
		creator, ok := s.repo.(ScheduledBookingCreator)
		if !ok {
			return nil, ErrInvalidInput
		}

		bufferMinutes := 0
		if s.availabilityChecker != nil {
			var err error
			bufferMinutes, err = s.availabilityChecker.BookingBufferMinutes(
				ctx,
				req.CleanerID,
			)
			if err != nil {
				return nil, err
			}
			if bufferMinutes < 0 {
				return nil, ErrInvalidInput
			}
		}

		if err := creator.CreateScheduled(
			ctx,
			booking,
			bufferMinutes,
		); err != nil {
			return nil, err
		}
	} else {
		if err := s.repo.Create(ctx, booking); err != nil {
			return nil, err
		}
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			booking.ID,
			clientID,
			"",
			"pending",
			"Booking created",
		); err != nil {
			return nil, err
		}
	}

	s.sendBookingNotification(
		ctx,
		booking.CleanerID,
		"New booking request",
		"A client has sent you a new booking request",
	)

	if req.ApplicationID != nil && *req.ApplicationID != 0 {
		if err := s.repo.MarkApplicationAccepted(ctx, *req.ApplicationID); err != nil {
			return nil, err
		}
	}
	return booking, nil
}

func (s *Service) GetByID(ctx context.Context, bookingID uint, userID uint, role string) (*Booking, error) {
	if bookingID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	booking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if role != "admin" && booking.ClientID != userID && booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	return booking, nil
}

func (s *Service) ListMine(ctx context.Context, userID uint) ([]Booking, error) {
	if userID == 0 {
		return nil, ErrInvalidInput
	}

	return s.repo.ListByUserID(ctx, userID)
}

func (s *Service) Confirm(
	ctx context.Context,
	bookingID uint,
	userID uint,
	role string,
) (*Booking, error) {
	return s.ConfirmWithProvider(
		ctx,
		bookingID,
		userID,
		role,
		ConfirmBookingRequest{},
	)
}

func (s *Service) ConfirmWithProvider(
	ctx context.Context,
	bookingID uint,
	userID uint,
	role string,
	req ConfirmBookingRequest,
) (*Booking, error) {
	booking, err := s.GetByID(ctx, bookingID, userID, role)
	if err != nil {
		return nil, err
	}

	if booking.Status != "pending" {
		return nil, ErrInvalidInput
	}

	// Only the assigned cleaner can authorise a provider company.
	if booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	if req.ProviderCompanyID != nil {
		if *req.ProviderCompanyID == 0 {
			return nil, ErrInvalidInput
		}

		if s.companyAttribution == nil {
			return nil, ErrInvalidInput
		}

		if err := s.companyAttribution.ValidateProviderCompany(
			ctx,
			*req.ProviderCompanyID,
			booking.CleanerID,
		); err != nil {
			return nil, err
		}
	}

	if err := s.repo.ConfirmWithProvider(
		ctx,
		bookingID,
		req.ProviderCompanyID,
	); err != nil {
		return nil, err
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			"confirmed",
			"Cleaner confirmed the booking",
		); err != nil {
			return nil, err
		}
	}

	s.sendBookingNotification(
		ctx,
		booking.ClientID,
		"Booking confirmed",
		"The cleaner confirmed your booking.",
	)

	updatedBooking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if s.emailService != nil {
		clientEmail, err := s.repo.GetUserEmail(
			ctx,
			updatedBooking.ClientID,
		)
		if err == nil && clientEmail != "" {
			_ = s.emailService.Send(
				ctx,
				emaildomain.BookingConfirmedEmail(clientEmail),
			)
		}
	}

	return updatedBooking, nil
}

func (s *Service) Start(ctx context.Context, bookingID uint, userID uint, role string) (*Booking, error) {
	booking, err := s.GetByID(ctx, bookingID, userID, role)
	if err != nil {
		return nil, err
	}

	if booking.Status != "confirmed" {
		return nil, ErrInvalidInput
	}

	if role != "admin" && booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	if err := s.repo.UpdateStatus(ctx, bookingID, "in_progress"); err != nil {
		return nil, err
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			"in_progress",
			"Cleaner started the booking",
		); err != nil {
			return nil, err
		}
	}

	s.sendBookingNotification(
		ctx,
		booking.ClientID,
		"Cleaner started",
		"The cleaner has started working on your booking",
	)

	return s.repo.GetByID(ctx, bookingID)
}

func (s *Service) Complete(ctx context.Context, bookingID uint, userID uint, role string) (*Booking, error) {
	booking, err := s.GetByID(ctx, bookingID, userID, role)
	if err != nil {
		return nil, err
	}

	if booking.Status != "confirmed" && booking.Status != "in_progress" {
		return nil, ErrInvalidInput
	}

	if role != "admin" && booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	if err := s.repo.CompleteWithJobTransaction(
		ctx,
		bookingID,
		booking.JobID,
		booking.CleanerID,
	); err != nil {
		return nil, err
	}

	if s.reputationRefresher != nil {
		if err := s.reputationRefresher(ctx, booking.CleanerID); err != nil {
			log.Printf(
				"Reputation refresh failed for cleaner %d after booking %d completion: %v",
				booking.CleanerID,
				bookingID,
				err,
			)
		}
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			"completed",
			"Work marked as completed",
		); err != nil {
			return nil, err
		}
	}

	s.sendBookingNotification(
		ctx,
		booking.ClientID,
		"Work marked complete",
		"The cleaner marked the work as completed. Please confirm and leave your review.",
	)

	updatedBooking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if s.emailService != nil {
		cleanerEmail, err := s.repo.GetUserEmail(ctx, updatedBooking.CleanerID)
		if err == nil && cleanerEmail != "" {
			_ = s.emailService.Send(
				ctx,
				emaildomain.BookingCompletedEmail(cleanerEmail),
			)
		}
	}

	return updatedBooking, nil
}

func (s *Service) Cancel(ctx context.Context, bookingID uint, userID uint, role string, req CancelBookingRequest) (*Booking, error) {
	req.Reason = strings.TrimSpace(req.Reason)

	if req.Reason == "" {
		return nil, ErrInvalidInput
	}

	booking, err := s.GetByID(ctx, bookingID, userID, role)
	if err != nil {
		return nil, err
	}

	if booking.Status == "completed" || booking.Status == "closed" || booking.Status == "cancelled" {
		return nil, ErrInvalidInput
	}

	if role != "admin" && booking.ClientID != userID && booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	if err := s.repo.Cancel(ctx, bookingID, userID, req.Reason); err != nil {
		return nil, err
	}

	if userID == booking.CleanerID && s.reputationRefresher != nil {
		if err := s.reputationRefresher(ctx, booking.CleanerID); err != nil {
			log.Printf(
				"Reputation refresh failed for cleaner %d after booking %d cancellation: %v",
				booking.CleanerID,
				bookingID,
				err,
			)
		}
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			"cancelled",
			req.Reason,
		); err != nil {
			return nil, err
		}
	}

	cancelMessage := "The booking was cancelled. Reason: " + req.Reason

	if booking.ClientID != userID {
		s.sendBookingNotification(
			ctx,
			booking.ClientID,
			"Booking cancelled",
			cancelMessage,
		)
	}

	if booking.CleanerID != userID {
		s.sendBookingNotification(
			ctx,
			booking.CleanerID,
			"Booking cancelled",
			cancelMessage,
		)
	}

	updatedBooking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if s.emailService != nil {
		clientEmail, err := s.repo.GetUserEmail(ctx, updatedBooking.ClientID)
		if err == nil && clientEmail != "" {
			_ = s.emailService.Send(ctx, emaildomain.BookingCancelledEmail(clientEmail, req.Reason))
		}
	}
	if s.emailService != nil {
		cleanerEmail, err := s.repo.GetUserEmail(ctx, updatedBooking.CleanerID)
		if err == nil && cleanerEmail != "" {
			_ = s.emailService.Send(ctx, emaildomain.BookingCancelledEmail(cleanerEmail, req.Reason))
		}
	}

	return updatedBooking, nil
}

func (s *Service) Close(ctx context.Context, bookingID uint, userID uint, role string, req CloseBookingRequest) (*Booking, error) {
	req.ClosureComment = strings.TrimSpace(req.ClosureComment)

	if bookingID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	if req.ClientRating < 1 || req.ClientRating > 5 {
		return nil, ErrInvalidInput
	}

	if req.ClosureComment == "" {
		return nil, ErrInvalidInput
	}

	booking, err := s.GetByID(ctx, bookingID, userID, role)
	if err != nil {
		return nil, err
	}

	if role != "admin" && booking.ClientID != userID {
		return nil, ErrForbidden
	}

	if booking.Status != "completed" {
		return nil, ErrInvalidInput
	}

	transcation := CloseBookingTransaction{
		BookingID:           bookingID,
		JobID:               booking.JobID,
		ClientID:            booking.ClientID,
		CleanerID:           booking.CleanerID,
		Rating:              req.ClientRating,
		WouldHireAgain:      req.ClientWouldHireAgain,
		Comment:             req.ClosureComment,
		AddToFavourites:     req.AddFavourites,
		SetAsPreferred:      req.SetAsPreferred,
		ChangedBy:           userID,
		PreviousStatus:      booking.Status,
		NotificationTitle:   "Booking closed",
		NotificationMessage: "The client confirmed completion and closed the booking.",
	}

	if err := s.repo.CloseWithTransaction(ctx, transcation); err != nil {
		return nil, err
	}

	if s.reputationRefresher != nil {
		if err := s.reputationRefresher(ctx, booking.CleanerID); err != nil {
			log.Printf(
				"Reputation refresh failed for cleaner %d after booking %d closure: %v",
				booking.CleanerID,
				bookingID,
				err,
			)
		}
	}

	s.awardBookingMilestones(ctx, booking.CleanerID, req.ClientRating)

	s.awardCompanyPlacementMilestone(ctx, booking)

	return s.repo.GetByID(ctx, bookingID)
}

func (s *Service) ReportNoShow(ctx context.Context, bookingID uint, userID uint, role string, req ReportNoShowRequest) (*Booking, error) {
	if bookingID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	req.Reason = strings.TrimSpace(req.Reason)

	if req.Reason == "" {
		return nil, ErrInvalidInput
	}

	booking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if role != "admin" && booking.ClientID != userID {
		return nil, ErrForbidden
	}

	if booking.Status != "confirmed" {
		return nil, ErrInvalidStatus
	}

	if booking.ScheduledAt == nil {
		return nil, ErrInvalidInput
	}

	reportAllowedAt := booking.ScheduledAt.Add(15 * time.Minute)

	if time.Now().Before(reportAllowedAt) {
		return nil, ErrNoShowTooEarly
	}

	if booking.NoShowStatus != "" &&
		booking.NoShowStatus != "none" {
		return nil, ErrNoShowAlreadyReported
	}

	if err := s.repo.ReportNoShow(
		ctx,
		bookingID,
		userID,
		req.Reason,
	); err != nil {
		return nil, err
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			booking.Status,
			"Cleaner no-show reported: "+req.Reason,
		); err != nil {
			return nil, err
		}
	}

	s.sendBookingNotification(
		ctx,
		booking.CleanerID,
		"No-show reported",
		"A client has reported that you did not arrive for a scheduled booking. You can respond to this report before it is reviewed.",
	)

	return s.repo.GetByID(ctx, bookingID)
}

func (s *Service) RespondToNoShow(ctx context.Context, bookingID uint, userID uint, role string, req RespondToNoShowRequest) (*Booking, error) {
	if bookingID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	req.Response = strings.TrimSpace(req.Response)

	if req.Response == "" {
		return nil, ErrInvalidInput
	}

	booking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if role != "admin" && booking.CleanerID != userID {
		return nil, ErrForbidden
	}

	if booking.NoShowStatus == "" ||
		booking.NoShowStatus == "none" {
		return nil, ErrNoShowNotReported
	}

	if booking.NoShowStatus == "confirmed" ||
		booking.NoShowStatus == "rejected" {
		return nil, ErrNoShowAlreadyReviewed
	}

	if booking.NoShowStatus == "disputed" ||
		booking.NoShowRespondedAt != nil {
		return nil, ErrNoShowResponseExists
	}

	if err := s.repo.RespondToNoShow(
		ctx,
		bookingID,
		req.Response,
	); err != nil {
		return nil, err
	}

	if s.bookingTimeLineService != nil {
		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			booking.Status,
			"Cleaner responded to no-show report",
		); err != nil {
			return nil, err
		}
	}

	s.sendBookingNotification(
		ctx,
		booking.ClientID,
		"No-show report updated",
		"The cleaner has responded to your no-show report. The report is awaiting review.",
	)

	return s.repo.GetByID(ctx, bookingID)
}

func (s *Service) ReviewNoShow(ctx context.Context, bookingID uint, userID uint, role string, req ReviewNoShowRequest) (*Booking, error) {
	if bookingID == 0 || userID == 0 {
		return nil, ErrInvalidInput
	}

	if role != "admin" {
		return nil, ErrForbidden
	}

	req.Decision = strings.ToLower(
		strings.TrimSpace(req.Decision),
	)

	req.Note = strings.TrimSpace(req.Note)

	if req.Decision != "confirmed" &&
		req.Decision != "rejected" {
		return nil, ErrInvalidNoShowDecision
	}

	booking, err := s.repo.GetByID(ctx, bookingID)
	if err != nil {
		return nil, err
	}

	if booking.NoShowStatus == "" ||
		booking.NoShowStatus == "none" {
		return nil, ErrNoShowNotReported
	}

	if booking.NoShowStatus == "confirmed" ||
		booking.NoShowStatus == "rejected" {
		return nil, ErrNoShowAlreadyReviewed
	}

	if err := s.repo.ReviewNoShow(
		ctx,
		bookingID,
		userID,
		req.Decision,
		req.Note,
	); err != nil {
		return nil, err
	}

	if req.Decision == "confirmed" && s.reputationRefresher != nil {
		if err := s.reputationRefresher(ctx, booking.CleanerID); err != nil {
			log.Printf(
				"Reputation refresh failed for cleaner %d after booking %d confirmed no-show: %v",
				booking.CleanerID,
				bookingID,
				err,
			)
		}
	}

	if s.bookingTimeLineService != nil {
		note := "No-show report " + req.Decision

		if req.Note != "" {
			note += ": " + req.Note
		}

		toStatus := booking.Status
		if req.Decision == "confirmed" {
			toStatus = "cancelled"
		}

		if err := s.bookingTimeLineService.Record(
			ctx,
			bookingID,
			userID,
			booking.Status,
			toStatus,
			note,
		); err != nil {
			return nil, err
		}
	}

	if req.Decision == "rejected" {
		s.sendBookingNotification(
			ctx,
			booking.ClientID,
			"No-show report reviewed",
			"The no-show report was reviewed and rejected.",
		)

		s.sendBookingNotification(
			ctx,
			booking.CleanerID,
			"No-show report rejected",
			"The no-show report against this booking was reviewed and rejected. It will not affect your reliability record.",
		)

		return s.repo.GetByID(ctx, bookingID)
	}

	s.sendBookingNotification(
		ctx,
		booking.ClientID,
		"No-show confirmed",
		"The cleaner no-show report was reviewed and confirmed.",
	)

	since90Days := time.Now().AddDate(0, 0, -90)

	confirmedWithin90Days, err := s.repo.CountConfirmedNoShows(
		ctx,
		booking.CleanerID,
		since90Days,
	)
	if err != nil {
		return nil, err
	}

	sinceSixMonths := time.Now().AddDate(0, -6, 0)

	confirmedWithinSixMonths, err := s.repo.CountConfirmedNoShows(
		ctx,
		booking.CleanerID,
		sinceSixMonths,
	)
	if err != nil {
		return nil, err
	}

	switch {
	case confirmedWithinSixMonths >= 3:
		s.sendBookingNotification(
			ctx,
			booking.CleanerID,
			"Account reliability review",
			"This no-show was confirmed. Repeated confirmed no-shows have triggered an account review.",
		)

	case confirmedWithin90Days >= 2:
		s.sendBookingNotification(
			ctx,
			booking.CleanerID,
			"Reliability warning",
			"This no-show was confirmed. Multiple confirmed no-shows within 90 days may lead to account restrictions.",
		)

	default:
		s.sendBookingNotification(
			ctx,
			booking.CleanerID,
			"No-show confirmed",
			"This no-show was confirmed and will form part of your reliability record.",
		)
	}

	return s.repo.GetByID(ctx, bookingID)
}

func (s *Service) sendBookingNotification(ctx context.Context, userID uint, title string, message string) {
	if s.notificationsService == nil || userID == 0 {
		return
	}

	_, _ = s.notificationsService.Create(ctx, notificationsdomain.CreateNotificationsRequest{
		UserID:  userID,
		Title:   title,
		Message: message,
		Type:    "booking",
	},
	)
}

func (s *Service) ProcessBookingReminders(ctx context.Context, now time.Time) error {
	if now.IsZero() {
		return ErrInvalidInput
	}

	horizon := now.Add(bookingReminderHorizon)

	bookings, err := s.repo.ListUpcomingForReminders(
		ctx,
		now,
		horizon,
	)
	if err != nil {
		return err
	}

	for i := range bookings {
		booking := &bookings[i]

		if booking.ScheduledAt == nil {
			continue
		}

		if booking.Status != "confirmed" {
			continue
		}

		timeUntilBooking := booking.ScheduledAt.Sub(now)

		if timeUntilBooking <= 0 {
			continue
		}

		// If the processor first sees a booking inside the 2-hour
		// window, send only the 2-hour reminder. Sending both the
		// 24-hour and 2-hour reminders together would be noisy
		if timeUntilBooking <= bookingReminder2h {
			if booking.Reminder2hSentAt != nil {
				continue
			}

			if err := s.sendBookingReminder(
				ctx,
				booking,
				"2h",
				"Booking starts soon",
				"Your booking starts in about 2 hours.",
			); err != nil {
				return err
			}

			if err := s.repo.Mark2HourReminderSent(
				ctx,
				booking.ID,
				now,
			); err != nil {
				return err
			}

			continue
		}

		if booking.Reminder24hSentAt != nil {
			continue
		}

		if err := s.sendBookingReminder(
			ctx,
			booking,
			"24h",
			"Booking reminder",
			"Your booking is coming up within the next 24 hours.",
		); err != nil {
			return err
		}

		if err := s.repo.Mark24HourReminderSent(
			ctx,
			booking.ID,
			now,
		); err != nil {
			return err
		}
	}

	return nil
}

func (s *Service) sendBookingReminder(ctx context.Context, booking *Booking, reminderType string, title string, message string) error {
	if booking == nil || booking.ID == 0 || booking.ClientID == 0 || booking.CleanerID == 0 {
		return ErrInvalidInput
	}

	if s.notificationsService == nil {
		return ErrInvalidInput
	}

	recipients := []uint{
		booking.ClientID,
		booking.CleanerID,
	}

	for _, userID := range recipients {
		dedupeKey := bookingReminderDedupeKey(
			booking.ID,
			userID,
			reminderType,
		)

		_, _, err := s.notificationsService.CreateOnce(
			ctx,
			dedupeKey,
			notificationsdomain.CreateNotificationsRequest{
				UserID:  userID,
				Title:   title,
				Message: message,
				Type:    "booking_reminder",
			},
		)
		if err != nil {
			return err
		}
	}

	return nil
}

func bookingReminderDedupeKey(bookingID uint, userID uint, reminderType string) string {
	return "booking_reminder:" +
		reminderType +
		":" +
		strconv.FormatUint(uint64(bookingID), 10) +
		":" +
		strconv.FormatUint(uint64(userID), 10)
}
