package bookings

import (
	"context"
	"errors"
	"testing"
	"time"

	notificationsdomain "github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

type mockRepository struct {
	hasScheduleConflictFn      func(context.Context, uint, time.Time, time.Time, uint) (bool, error)
	createFn                   func(context.Context, *Booking) error
	createScheduledFn          func(context.Context, *Booking, int) error
	getByIDFn                  func(context.Context, uint) (*Booking, error)
	listByUserIDFn             func(context.Context, uint) ([]Booking, error)
	updateStatusFn             func(context.Context, uint, string) error
	completeFn                 func(context.Context, uint, string) error
	cancelFn                   func(context.Context, uint, uint, string) error
	getUserEmailFn             func(context.Context, uint) (string, error)
	closeFn                    func(context.Context, uint, int, bool, string) error
	markJobCompletedFn         func(context.Context, uint) error
	markApplicationAcceptedFn  func(context.Context, uint) error
	closeWithTransactionFn     func(context.Context, CloseBookingTransaction) error
	reportNoShowFn             func(context.Context, uint, uint, string) error
	respondToNoShowFn          func(context.Context, uint, string) error
	reviewNoShowFn             func(context.Context, uint, uint, string, string) error
	countConfirmedNoShowsFn    func(context.Context, uint, time.Time) (int, error)
	listUpcomingForRemindersFn func(context.Context, time.Time, time.Time) ([]Booking, error)
	mark24HourReminderSentFn   func(context.Context, uint, time.Time) error
	mark2HourReminderSentFn    func(context.Context, uint, time.Time) error
	confirmWithProviderFn      func(context.Context, uint, *uint) error
}

func (m *mockRepository) Create(ctx context.Context, booking *Booking) error {
	if m.createFn != nil {
		return m.createFn(ctx, booking)
	}
	return nil
}

func (m *mockRepository) CreateScheduled(
	ctx context.Context,
	booking *Booking,
	bufferMinutes int,
) error {
	if m.createScheduledFn != nil {
		return m.createScheduledFn(ctx, booking, bufferMinutes)
	}

	return m.Create(ctx, booking)
}
func (m *mockRepository) GetByID(ctx context.Context, id uint) (*Booking, error) {
	if m.getByIDFn != nil {
		return m.getByIDFn(ctx, id)
	}
	return nil, nil
}

func (m *mockRepository) ListByUserID(ctx context.Context, userID uint) ([]Booking, error) {
	if m.listByUserIDFn != nil {
		return m.listByUserIDFn(ctx, userID)
	}
	return nil, nil
}

func (m *mockRepository) UpdateStatus(ctx context.Context, bookingID uint, status string) error {
	if m.updateStatusFn != nil {
		return m.updateStatusFn(ctx, bookingID, status)
	}
	return nil
}

func (m *mockRepository) ConfirmWithProvider(
	ctx context.Context,
	bookingID uint,
	providerCompanyID *uint,
) error {
	if m.confirmWithProviderFn != nil {
		return m.confirmWithProviderFn(ctx, bookingID, providerCompanyID)
	}

	return m.UpdateStatus(ctx, bookingID, "confirmed")
}

func (m *mockRepository) Complete(ctx context.Context, bookingID uint, status string) error {
	if m.completeFn != nil {
		return m.completeFn(ctx, bookingID, status)
	}
	return nil
}
func (m *mockRepository) Cancel(ctx context.Context, bookingID uint, cancelledBy uint, reason string) error {
	if m.cancelFn != nil {
		return m.cancelFn(
			ctx,
			bookingID,
			cancelledBy,
			reason,
		)
	}

	return nil
}

func (m *mockRepository) GetUserEmail(ctx context.Context, userID uint) (string, error) {
	if m.getUserEmailFn != nil {
		return m.getUserEmailFn(ctx, userID)
	}
	return "", nil
}

func (m *mockRepository) Close(ctx context.Context, bookingID uint, rating int, wouldHireAgain bool, comment string) error {
	if m.closeFn != nil {
		return m.closeFn(ctx, bookingID, rating, wouldHireAgain, comment)
	}
	return nil
}

func (m *mockRepository) MarkJobCompleted(ctx context.Context, jobID uint) error {
	if m.markJobCompletedFn != nil {
		return m.markJobCompletedFn(ctx, jobID)
	}
	return nil
}

func (m *mockRepository) MarkApplicationAccepted(ctx context.Context, applicationID uint) error {
	if m.markApplicationAcceptedFn != nil {
		return m.markApplicationAcceptedFn(ctx, applicationID)
	}
	return nil
}

func (m *mockRepository) CloseWithTransaction(ctx context.Context, tx CloseBookingTransaction) error {
	if m.closeWithTransactionFn != nil {
		return m.closeWithTransactionFn(ctx, tx)
	}
	return nil
}

func (m *mockRepository) HasScheduleConflict(
	ctx context.Context,
	cleanerID uint,
	startAt time.Time,
	endAt time.Time,
	excludeBookingID uint,
) (bool, error) {
	if m.hasScheduleConflictFn != nil {
		return m.hasScheduleConflictFn(
			ctx,
			cleanerID,
			startAt,
			endAt,
			excludeBookingID,
		)
	}

	return false, nil
}

func (m *mockRepository) ReportNoShow(ctx context.Context, bookingID uint, reportedBy uint, reason string,
) error {
	if m.reportNoShowFn != nil {
		return m.reportNoShowFn(
			ctx,
			bookingID,
			reportedBy,
			reason,
		)
	}

	return nil
}

func (m *mockRepository) RespondToNoShow(ctx context.Context, bookingID uint, response string,
) error {
	if m.respondToNoShowFn != nil {
		return m.respondToNoShowFn(
			ctx,
			bookingID,
			response,
		)
	}

	return nil
}

func (m *mockRepository) ReviewNoShow(ctx context.Context, bookingID uint, reviewedBy uint, decision string, note string,
) error {
	if m.reviewNoShowFn != nil {
		return m.reviewNoShowFn(
			ctx,
			bookingID,
			reviewedBy,
			decision,
			note,
		)
	}

	return nil
}

func (m *mockRepository) CountConfirmedNoShows(ctx context.Context, cleanerID uint, since time.Time,
) (int, error) {
	if m.countConfirmedNoShowsFn != nil {
		return m.countConfirmedNoShowsFn(
			ctx,
			cleanerID,
			since,
		)
	}

	return 0, nil
}

func (m *mockRepository) ListUpcomingForReminders(ctx context.Context, now time.Time, horizon time.Time) ([]Booking, error) {
	if m.listUpcomingForRemindersFn != nil {
		return m.listUpcomingForRemindersFn(
			ctx,
			now,
			horizon,
		)
	}

	return nil, nil
}

func (m *mockRepository) Mark24HourReminderSent(ctx context.Context, bookingID uint, sentAt time.Time) error {
	if m.mark24HourReminderSentFn != nil {
		return m.mark24HourReminderSentFn(
			ctx,
			bookingID,
			sentAt,
		)
	}

	return nil
}

func (m *mockRepository) Mark2HourReminderSent(ctx context.Context, bookingID uint, sentAt time.Time) error {
	if m.mark2HourReminderSentFn != nil {
		return m.mark2HourReminderSentFn(
			ctx,
			bookingID,
			sentAt,
		)
	}

	return nil
}

type mockReminderNotificationRepository struct {
	createOnceFn func(
		context.Context,
		*notificationsdomain.Notification,
		string,
	) (bool, error)
}

type mockBookingCompanyAttribution struct {
	getHiringCompanyIDFn func(
		ctx context.Context,
		jobID uint,
		clientID uint,
	) (*uint, error)

	validateProviderCompanyFn func(
		ctx context.Context,
		companyID uint,
		cleanerID uint,
	) error
}

func (m *mockBookingCompanyAttribution) GetHiringCompanyID(
	ctx context.Context,
	jobID uint,
	clientID uint,
) (*uint, error) {
	if m.getHiringCompanyIDFn != nil {
		return m.getHiringCompanyIDFn(ctx, jobID, clientID)
	}

	return nil, nil
}

func (m *mockBookingCompanyAttribution) ValidateProviderCompany(
	ctx context.Context,
	companyID uint,
	cleanerID uint,
) error {
	if m.validateProviderCompanyFn != nil {
		return m.validateProviderCompanyFn(ctx, companyID, cleanerID)
	}

	return nil
}

func (m *mockReminderNotificationRepository) Create(ctx context.Context, notification *notificationsdomain.Notification) error {
	return nil
}

func (m *mockReminderNotificationRepository) CreateOnce(ctx context.Context, notification *notificationsdomain.Notification, dedupeKey string) (bool, error) {
	if m.createOnceFn != nil {
		return m.createOnceFn(
			ctx,
			notification,
			dedupeKey,
		)
	}

	return true, nil
}

func (m *mockReminderNotificationRepository) ListByUserID(ctx context.Context, userID uint) ([]notificationsdomain.Notification, error) {
	return nil, nil
}

func (m *mockReminderNotificationRepository) ListUnreadByUserID(ctx context.Context, userID uint) ([]notificationsdomain.Notification, error) {
	return nil, nil
}

func (m *mockReminderNotificationRepository) MarkAsRead(ctx context.Context, id uint, userID uint) error {
	return nil
}

func (m *mockReminderNotificationRepository) CountUnreadByUserID(ctx context.Context, userID uint) (int, error) {
	return 0, nil
}

func (m *mockReminderNotificationRepository) MarkAllAsRead(ctx context.Context, userID uint) error {
	return nil
}

func TestNewService(t *testing.T) {
	repo := &mockRepository{}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	if service == nil {
		t.Fatal("expected service")
	}

	if service.repo != repo {
		t.Fatal("repository not assigned")
	}
}

func TestService_Create_InvalidInput(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	_, err := service.Create(context.Background(), 0, CreateBookingRequest{})

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput got %v", err)
	}
}

func TestService_GetByID_InvalidInput(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	_, err := service.GetByID(context.Background(), 0, 0, "client")

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput got %v", err)
	}
}

func TestService_ListMine_InvalidInput(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	_, err := service.ListMine(context.Background(), 0)

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput got %v", err)
	}
}

func TestService_Create_Success(t *testing.T) {
	repo := &mockRepository{
		createFn: func(ctx context.Context, booking *Booking) error {
			booking.ID = 12
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	startAt := time.Now().Add(48 * time.Hour)
	endAt := startAt.Add(2 * time.Hour)

	req := CreateBookingRequest{
		JobID:          10,
		CleanerID:      30,
		ScheduledAt:    startAt.Format(time.RFC3339),
		ScheduledEndAt: endAt.Format(time.RFC3339),
	}

	booking, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.ID != 12 {
		t.Fatalf("expected booking ID 12, got %d", booking.ID)
	}

	if booking.JobID != 10 {
		t.Fatalf("expected job ID 10, got %d", booking.JobID)
	}

	if booking.ClientID != 5 {
		t.Fatalf("expected client ID 5, got %d", booking.ClientID)
	}

	if booking.CleanerID != 30 {
		t.Fatalf("expected cleaner ID 8, got %d", booking.CleanerID)
	}

	if booking.Status != "pending" {
		t.Fatalf("expected pending status, got %q", booking.Status)
	}

	if booking.ScheduledAt == nil {
		t.Fatal("expected scheduled time")
	}
}

func TestService_Create_WithoutScheduledAt(t *testing.T) {
	repo := &mockRepository{
		createFn: func(ctx context.Context, booking *Booking) error {
			booking.ID = 13
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	req := CreateBookingRequest{
		JobID:       3,
		CleanerID:   8,
		ScheduledAt: "   ",
	}

	booking, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking.ScheduledAt != nil {
		t.Fatalf("expected nil scheduled time, got %v", booking.ScheduledAt)
	}
}

func TestService_Create_InvalidScheduledAt(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	req := CreateBookingRequest{
		JobID:       3,
		CleanerID:   8,
		ScheduledAt: "tomorrow morning",
	}

	booking, err := service.Create(context.Background(), 5, req)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Create_RepositoryError(t *testing.T) {
	expectedErr := errors.New("create failed")

	repo := &mockRepository{
		createFn: func(ctx context.Context, booking *Booking) error {
			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	req := CreateBookingRequest{
		JobID:     3,
		CleanerID: 8,
	}

	booking, err := service.Create(context.Background(), 5, req)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Create_MarksApplicationAccepted(t *testing.T) {
	applicationID := uint(21)
	markCalled := false

	repo := &mockRepository{
		createFn: func(ctx context.Context, booking *Booking) error {
			booking.ID = 14
			return nil
		},
		markApplicationAcceptedFn: func(ctx context.Context, id uint) error {
			markCalled = true

			if id != applicationID {
				t.Fatalf("expected application ID %d, got %d", applicationID, id)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	req := CreateBookingRequest{
		JobID:         3,
		ApplicationID: &applicationID,
		CleanerID:     8,
	}

	booking, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if !markCalled {
		t.Fatal("expected MarkApplicationAccepted to be called")
	}
}

func TestService_Create_MarkApplicationAcceptedError(t *testing.T) {
	applicationID := uint(21)
	expectedErr := errors.New("application update failed")

	repo := &mockRepository{
		createFn: func(ctx context.Context, booking *Booking) error {
			booking.ID = 14
			return nil
		},
		markApplicationAcceptedFn: func(ctx context.Context, id uint) error {
			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	req := CreateBookingRequest{
		JobID:         3,
		ApplicationID: &applicationID,
		CleanerID:     8,
	}

	booking, err := service.Create(context.Background(), 5, req)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_GetByID_ClientSuccess(t *testing.T) {
	expectedBooking := &Booking{
		ID:        10,
		ClientID:  5,
		CleanerID: 8,
		Status:    "pending",
	}

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			if id != 10 {
				t.Fatalf("expected booking ID 10, got %d", id)
			}

			return expectedBooking, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.GetByID(context.Background(), 10, 5, "client")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking != expectedBooking {
		t.Fatal("expected returned booking")
	}
}

func TestService_GetByID_CleanerSuccess(t *testing.T) {
	expectedBooking := &Booking{
		ID:        10,
		ClientID:  5,
		CleanerID: 8,
	}

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return expectedBooking, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.GetByID(context.Background(), 10, 8, "cleaner")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking != expectedBooking {
		t.Fatal("expected returned booking")
	}
}

func TestService_GetByID_AdminSuccess(t *testing.T) {
	expectedBooking := &Booking{
		ID:        10,
		ClientID:  5,
		CleanerID: 8,
	}

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return expectedBooking, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.GetByID(context.Background(), 10, 99, "admin")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking != expectedBooking {
		t.Fatal("expected returned booking")
	}
}

func TestService_GetByID_Forbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        10,
				ClientID:  5,
				CleanerID: 8,
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.GetByID(context.Background(), 10, 20, "client")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_GetByID_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return nil, expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.GetByID(context.Background(), 10, 5, "client")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_ListMine_Success(t *testing.T) {
	expectedBookings := []Booking{
		{
			ID:        1,
			ClientID:  5,
			CleanerID: 8,
		},
		{
			ID:        2,
			ClientID:  9,
			CleanerID: 5,
		},
	}

	repo := &mockRepository{
		listByUserIDFn: func(ctx context.Context, userID uint) ([]Booking, error) {
			if userID != 5 {
				t.Fatalf("expected user ID 5, got %d", userID)
			}

			return expectedBookings, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	bookings, err := service.ListMine(context.Background(), 5)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(bookings) != 2 {
		t.Fatalf("expected 2 bookings, got %d", len(bookings))
	}

	if bookings[0].ID != 1 {
		t.Fatalf("expected first booking ID 1, got %d", bookings[0].ID)
	}
}

func TestService_ListMine_RepositoryError(t *testing.T) {
	expectedErr := errors.New("list failed")

	repo := &mockRepository{
		listByUserIDFn: func(ctx context.Context, userID uint) ([]Booking, error) {
			return nil, expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	bookings, err := service.ListMine(context.Background(), 5)

	if bookings != nil {
		t.Fatalf("expected nil bookings, got %+v", bookings)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Confirm_Success(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "pending",
			}, nil
		},
		updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
			if bookingID != 1 {
				t.Fatalf("expected bookingID 1 got %d", bookingID)
			}

			if status != "confirmed" {
				t.Fatalf("expected confirmed got %s", status)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Confirm(context.Background(), 1, 8, "cleaner")
	if err != nil {
		t.Fatal(err)
	}

	if booking.Status != "pending" && booking.ID != 1 {
		t.Fatal("unexpected booking returned")
	}
}

func TestService_Confirm_InvalidStatus(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Confirm(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}

func TestService_Confirm_Forbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "pending",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Confirm(context.Background(), 1, 22, "cleaner")

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
}

func TestService_Confirm_UpdateStatusError(t *testing.T) {
	expected := errors.New("update failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "pending",
			}, nil
		},
		updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
			return expected
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Confirm(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, expected) {
		t.Fatal(err)
	}
}

func TestService_Start_Success(t *testing.T) {
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "in_progress",
			}, nil
		},
		updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
			if bookingID != 1 {
				t.Fatalf("expected booking ID 1, got %d", bookingID)
			}

			if status != "in_progress" {
				t.Fatalf("expected in_progress, got %q", status)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Start(context.Background(), 1, 8, "cleaner")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "in_progress" {
		t.Fatalf("expected in_progress, got %q", booking.Status)
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID to be called twice, got %d", getCalls)
	}
}

func TestService_Start_InvalidStatus(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "pending",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Start(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Start_Forbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "confirmed",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Start(context.Background(), 1, 5, "client")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_Start_UpdateStatusError(t *testing.T) {
	expectedErr := errors.New("update failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "confirmed",
			}, nil
		},
		updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Start(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Start_FinalGetByIDError(t *testing.T) {
	expectedErr := errors.New("reload failed")
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return nil, expectedErr
		},
		updateStatusFn: func(ctx context.Context, bookingID uint, status string) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Start(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Complete_Success(t *testing.T) {
	getCalls := 0
	completeCalled := false
	jobCompletedCalled := false
	refreshCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					JobID:     7,
					ClientID:  5,
					CleanerID: 8,
					Status:    "in_progress",
				}, nil
			}

			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
		completeFn: func(ctx context.Context, bookingID uint, status string) error {
			completeCalled = true

			if bookingID != 1 {
				t.Fatalf("expected booking ID 1, got %d", bookingID)
			}

			if status != "completed" {
				t.Fatalf("expected completed, got %q", status)
			}

			return nil
		},
		markJobCompletedFn: func(ctx context.Context, jobID uint) error {
			jobCompletedCalled = true

			if jobID != 7 {
				t.Fatalf("expected job ID 7, got %d", jobID)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++

		if !completeCalled || !jobCompletedCalled {
			t.Fatal("reputation refreshed before booking and job completion")
		}

		if cleanerID != 8 {
			t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
		}

		if refreshCalls != 1 {
			t.Fatalf("expected 1 reputation refresh, got %d", refreshCalls)
		}

		return nil
	})

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "completed" {
		t.Fatalf("expected completed, got %q", booking.Status)
	}

	if !completeCalled {
		t.Fatal("expected Complete to be called")
	}

	if !jobCompletedCalled {
		t.Fatal("expected MarkJobCompleted to be called")
	}
}

func TestService_Complete_FromConfirmedStatus(t *testing.T) {
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					JobID:     7,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
		completeFn: func(ctx context.Context, bookingID uint, status string) error {
			return nil
		},
		markJobCompletedFn: func(ctx context.Context, jobID uint) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking.Status != "completed" {
		t.Fatalf("expected completed, got %q", booking.Status)
	}
}

func TestService_Complete_InvalidStatus(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "pending",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Complete_Forbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "in_progress",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Complete(context.Background(), 1, 5, "client")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_Complete_RepositoryError(t *testing.T) {
	expectedErr := errors.New("complete failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "in_progress",
			}, nil
		},
		completeFn: func(ctx context.Context, bookingID uint, status string) error {
			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Complete_MarkJobCompletedError(t *testing.T) {
	expectedErr := errors.New("job update failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "in_progress",
			}, nil
		},
		completeFn: func(ctx context.Context, bookingID uint, status string) error {
			return nil
		},
		markJobCompletedFn: func(ctx context.Context, jobID uint) error {
			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	refreshCalls := 0

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++
		return nil
	})

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if refreshCalls != 0 {
		t.Fatalf("expected no reputation refresh after repository failure, got %d", refreshCalls)
	}
}

func TestService_Complete_ReputationRefreshError(t *testing.T) {
	getCalls := 0
	refreshCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			status := "in_progress"
			if getCalls > 1 {
				status = "completed"
			}

			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    status,
			}, nil
		},
		completeFn: func(ctx context.Context, bookingID uint, status string) error {
			return nil
		},
		markJobCompletedFn: func(ctx context.Context, jobID uint) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++

		if cleanerID != 8 {
			t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
		}

		return errors.New("reputation database unavailable")
	})

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")

	if err != nil {
		t.Fatalf("completion should succeed despite refresh failure: %v", err)
	}

	if booking == nil || booking.Status != "completed" {
		t.Fatalf("expected completed booking, got %+v", booking)
	}

	if refreshCalls != 1 {
		t.Fatalf("expected 1 reputation refresh attempt, got %d", refreshCalls)
	}

	if getCalls != 2 {
		t.Fatalf("expected 2 booking lookups, got %d", getCalls)
	}
}

func TestService_Complete_FinalGetByIDError(t *testing.T) {
	expectedErr := errors.New("reload failed")
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					JobID:     7,
					ClientID:  5,
					CleanerID: 8,
					Status:    "in_progress",
				}, nil
			}

			return nil, expectedErr
		},
		completeFn: func(ctx context.Context, bookingID uint, status string) error {
			return nil
		},
		markJobCompletedFn: func(ctx context.Context, jobID uint) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Complete(context.Background(), 1, 8, "cleaner")

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Cancel_InvalidReason(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{},
	)

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Cancel_Success(t *testing.T) {
	getCalls := 0
	cancelCalled := false
	refreshCalls := 0
	cancelSaved := false

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return &Booking{
				ID:                 1,
				ClientID:           5,
				CleanerID:          8,
				Status:             "cancelled",
				CancellationReason: "Cleaner unavailable",
			}, nil
		},
		cancelFn: func(
			_ context.Context,
			bookingID uint,
			cancelledBy uint,
			reason string,
		) error {
			cancelCalled = true
			cancelSaved = true

			if bookingID != 1 {
				t.Fatalf("expected booking id 1, got %d", bookingID)
			}

			if cancelledBy != 5 {
				t.Fatalf("expected cancelled by 5, got %d", cancelledBy)
			}

			if reason != "Cleaner unavailable" {
				t.Fatalf("unexpected reason %q", reason)
			}

			return nil
		},
	}
	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++

		if !cancelSaved {
			t.Fatal("reputation refreshed before cancellation was saved")
		}

		if cleanerID != 8 {
			t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
		}

		if refreshCalls != 1 {
			t.Fatalf("expected 1 reputation refresh, got %d", refreshCalls)
		}

		return nil
	})

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{
			Reason: "Cleaner unavailable",
		},
	)

	if err != nil {
		t.Fatal(err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "cancelled" {
		t.Fatalf("expected cancelled, got %q", booking.Status)
	}

	if !cancelCalled {
		t.Fatal("expected Cancel() to be called")
	}
}

func TestService_Cancel_CompletedBooking(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{
			Reason: "Reason",
		},
	)

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}

func TestService_Cancel_ClosedBooking(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{
			Reason: "Reason",
		},
	)

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatal(err)
	}
}

func TestService_Cancel_Forbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "confirmed",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		99,
		"client",
		CancelBookingRequest{
			Reason: "Reason",
		},
	)

	if booking != nil {
		t.Fatal("expected nil booking")
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatal(err)
	}
}

func TestService_Cancel_GetByIDError(t *testing.T) {
	expectedErr := errors.New("booking lookup failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return nil, expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{
			Reason: "Plans changed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Cancel_CleanerSuccess(t *testing.T) {
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return &Booking{
				ID:                 1,
				ClientID:           5,
				CleanerID:          8,
				Status:             "cancelled",
				CancellationReason: "Unable to attend",
			}, nil
		},
		cancelFn: func(
			_ context.Context,
			bookingID uint,
			cancelledBy uint,
			reason string,
		) error {
			if bookingID != 1 {
				t.Fatalf("expected booking id 1, got %d", bookingID)
			}

			if cancelledBy != 8 {
				t.Fatalf("expected cancelled by 8, got %d", cancelledBy)
			}

			if reason != "Unable to attend" {
				t.Fatalf("unexpected reason %q", reason)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		8,
		"cleaner",
		CancelBookingRequest{
			Reason: "Unable to attend",
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "cancelled" {
		t.Fatalf("expected cancelled, got %q", booking.Status)
	}
}

func TestService_Cancel_AdminSuccess(t *testing.T) {
	getCalls := 0
	refreshCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return &Booking{
				ID:                 1,
				ClientID:           5,
				CleanerID:          8,
				Status:             "cancelled",
				CancellationReason: "Administrative cancellation",
			}, nil
		},
		cancelFn: func(
			_ context.Context,
			bookingID uint,
			cancelledBy uint,
			reason string,
		) error {
			if bookingID != 1 {
				t.Fatalf("expected booking id 1, got %d", bookingID)
			}

			if cancelledBy != 99 {
				t.Fatalf("expected cancelled by 99, got %d", cancelledBy)
			}

			// around line 1449
			if reason != "Administrative cancellation" {
				t.Fatalf("unexpected reason %q", reason)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++
		return nil
	})

	booking, err := service.Cancel(
		context.Background(),
		1,
		99,
		"admin",
		CancelBookingRequest{
			Reason: "Administrative cancellation",
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "cancelled" {
		t.Fatalf("expected cancelled, got %q", booking.Status)
	}

	if refreshCalls != 0 {
		t.Fatalf("expected no reputation refresh, got %d", refreshCalls)
	}
}

func TestService_Cancel_ReputationRefreshError(t *testing.T) {
	getCalls := 0
	refreshCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			status := "confirmed"
			if getCalls > 1 {
				status = "cancelled"
			}

			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    status,
			}, nil
		},
		cancelFn: func(
			ctx context.Context,
			bookingID uint,
			cancelledBy uint,
			reason string,
		) error {
			if cancelledBy != 8 {
				t.Fatalf("expected cleaner 8, got %d", cancelledBy)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++

		if cleanerID != 8 {
			t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
		}

		return errors.New("reputation database unavailable")
	})

	booking, err := service.Cancel(
		context.Background(),
		1,
		8,
		"cleaner",
		CancelBookingRequest{
			Reason: "Unable to attend",
		},
	)

	if err != nil {
		t.Fatalf("cancellation should succeed despite reputation refresh failure: %v", err)
	}

	if booking == nil || booking.Status != "cancelled" {
		t.Fatalf("expected cancelled booking, got %+v", booking)
	}

	if refreshCalls != 1 {
		t.Fatalf("expected 1 reputation refresh attempt, got %d", refreshCalls)
	}
}

func TestService_Cancel_RepositoryError(t *testing.T) {
	expectedErr := errors.New("cancel update failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				ClientID:  5,
				CleanerID: 8,
				Status:    "confirmed",
			}, nil
		},
		cancelFn: func(
			_ context.Context,
			bookingID uint,
			cancelledBy uint,
			reason string,
		) error {
			if bookingID != 1 {
				t.Fatalf("expected booking id 1, got %d", bookingID)
			}

			if cancelledBy != 5 {
				t.Fatalf("expected cancelled by 5, got %d", cancelledBy)
			}

			// around line 1508
			if reason != "Plans changed" {
				t.Fatalf("unexpected reason %q", reason)
			}

			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	refreshCalls := 0

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++
		return nil
	})

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{
			Reason: "Plans changed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if refreshCalls != 0 {
		t.Fatalf("expected no reputation refresh, got %d", refreshCalls)
	}
}

func TestService_Cancel_FinalGetByIDError(t *testing.T) {
	expectedErr := errors.New("booking reload failed")
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					ClientID:  5,
					CleanerID: 8,
					Status:    "confirmed",
				}, nil
			}

			return nil, expectedErr
		},
		cancelFn: func(
			_ context.Context,
			bookingID uint,
			cancelledBy uint,
			reason string,
		) error {
			if bookingID != 1 {
				t.Fatalf("expected booking id 1, got %d", bookingID)
			}

			if cancelledBy != 5 {
				t.Fatalf("expected cancelled by 5, got %d", cancelledBy)
			}

			// around line 1570
			if reason != "Plans changed" {
				t.Fatalf("unexpected reason %q", reason)
			}

			return nil
		},
	}
	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Cancel(
		context.Background(),
		1,
		5,
		"client",
		CancelBookingRequest{
			Reason: "Plans changed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID to be called twice, got %d", getCalls)
	}
}

func TestService_Close_InvalidBookingID(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		0,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Close_InvalidUserID(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		0,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Close_RatingTooLow(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   0,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Close_RatingTooHigh(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   6,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Close_BlankComment(t *testing.T) {
	service := NewService(&mockRepository{}, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "   ",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Close_GetByIDError(t *testing.T) {
	expectedErr := errors.New("booking lookup failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return nil, expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_Close_CleanerForbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		8,
		"cleaner",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_Close_InvalidStatus(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "in_progress",
			}, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput, got %v", err)
	}
}

func TestService_Close_Success(t *testing.T) {
	getCalls := 0
	transactionCalled := false
	refreshCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if id != 1 {
				t.Fatalf("expected booking ID 1, got %d", id)
			}

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					JobID:     7,
					ClientID:  5,
					CleanerID: 8,
					Status:    "completed",
				}, nil
			}

			rating := 5
			hireAgain := true

			return &Booking{
				ID:                        1,
				JobID:                     7,
				ClientID:                  5,
				CleanerID:                 8,
				Status:                    "closed",
				ClosureStatus:             "closed",
				ClosureComment:            "Excellent cleaner",
				ClientConfirmedCompletion: true,
				ClientWouldHireAgain:      &hireAgain,
				ClientRating:              &rating,
			}, nil
		},
		closeWithTransactionFn: func(ctx context.Context, transaction CloseBookingTransaction) error {
			transactionCalled = true

			if transaction.BookingID != 1 {
				t.Fatalf("expected booking ID 1, got %d", transaction.BookingID)
			}

			if transaction.JobID != 7 {
				t.Fatalf("expected job ID 7, got %d", transaction.JobID)
			}

			if transaction.ClientID != 5 {
				t.Fatalf("expected client ID 5, got %d", transaction.ClientID)
			}

			if transaction.CleanerID != 8 {
				t.Fatalf("expected cleaner ID 8, got %d", transaction.CleanerID)
			}

			if transaction.Rating != 5 {
				t.Fatalf("expected rating 5, got %d", transaction.Rating)
			}

			if !transaction.WouldHireAgain {
				t.Fatal("expected WouldHireAgain to be true")
			}

			if transaction.Comment != "Excellent cleaner" {
				t.Fatalf("expected trimmed comment, got %q", transaction.Comment)
			}

			if !transaction.AddToFavourites {
				t.Fatal("expected AddToFavourites to be true")
			}

			if !transaction.SetAsPreferred {
				t.Fatal("expected SetAsPreferred to be true")
			}

			if transaction.ChangedBy != 5 {
				t.Fatalf("expected ChangedBy 5, got %d", transaction.ChangedBy)
			}

			if transaction.PreviousStatus != "completed" {
				t.Fatalf(
					"expected previous status completed, got %q",
					transaction.PreviousStatus,
				)
			}

			if transaction.NotificationTitle != "Booking closed" {
				t.Fatalf(
					"expected notification title Booking closed, got %q",
					transaction.NotificationTitle,
				)
			}

			expectedMessage := "The client confirmed completion and closed the booking."
			if transaction.NotificationMessage != expectedMessage {
				t.Fatalf(
					"expected notification message %q, got %q",
					expectedMessage,
					transaction.NotificationMessage,
				)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			refreshCalls++

			if !transactionCalled {
				t.Fatal("reputation refreshed before transaction completed")
			}

			if cleanerID != 8 {
				t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
			}

			if refreshCalls != 1 {
				t.Fatalf("expected reputation refresh once, got %d", refreshCalls)
			}

			return nil

		},
	)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientConfirmedCompletion: true,
			ClientRating:              5,
			ClientWouldHireAgain:      true,
			ClosureComment:            "  Excellent cleaner  ",
			AddFavourites:             true,
			SetAsPreferred:            true,
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "closed" {
		t.Fatalf("expected closed status, got %q", booking.Status)
	}

	if booking.ClosureComment != "Excellent cleaner" {
		t.Fatalf(
			"expected closure comment Excellent cleaner, got %q",
			booking.ClosureComment,
		)
	}

	if !transactionCalled {
		t.Fatal("expected CloseWithTransaction to be called")
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID to be called twice, got %d", getCalls)
	}
}

func TestService_Close_AdminSuccess(t *testing.T) {
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					JobID:     7,
					ClientID:  5,
					CleanerID: 8,
					Status:    "completed",
				}, nil
			}

			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "closed",
			}, nil
		},
		closeWithTransactionFn: func(ctx context.Context, transaction CloseBookingTransaction) error {
			if transaction.ChangedBy != 99 {
				t.Fatalf("expected ChangedBy 99, got %d", transaction.ChangedBy)
			}

			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		99,
		"admin",
		CloseBookingRequest{
			ClientRating:   4,
			ClosureComment: "Closed by administrator",
		},
	)

	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.Status != "closed" {
		t.Fatalf("expected closed status, got %q", booking.Status)
	}
}

func TestService_Close_TransactionError(t *testing.T) {
	expectedErr := errors.New("transaction failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    "completed",
			}, nil
		},
		closeWithTransactionFn: func(ctx context.Context, transaction CloseBookingTransaction) error {
			return expectedErr
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	refreshCalls := 0

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			refreshCalls++
			return nil
		},
	)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if refreshCalls != 0 {
		t.Fatalf(
			"expected no reputation refresh after failed transaction, got %d",
			refreshCalls,
		)
	}
}

func TestService_Close_ReputationRefreshError(t *testing.T) {
	refreshCalls := 0
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			status := "completed"
			if getCalls > 1 {
				status = "closed"
			}

			return &Booking{
				ID:        1,
				JobID:     7,
				ClientID:  5,
				CleanerID: 8,
				Status:    status,
			}, nil
		},
		closeWithTransactionFn: func(
			ctx context.Context,
			transaction CloseBookingTransaction,
		) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(
		func(ctx context.Context, cleanerID uint) error {
			refreshCalls++

			if cleanerID != 8 {
				t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
			}

			return errors.New("reputation database unavailable")
		},
	)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if err != nil {
		t.Fatalf("booking closure should succeed despite refresh failure: %v", err)
	}

	if booking == nil || booking.Status != "closed" {
		t.Fatalf("expected closed booking, got %+v", booking)
	}

	if refreshCalls != 1 {
		t.Fatalf("expected one refresh attempt, got %d", refreshCalls)
	}

	if getCalls != 2 {
		t.Fatalf("expected two booking lookups, got %d", getCalls)
	}
}

func TestService_Close_FinalGetByIDError(t *testing.T) {
	expectedErr := errors.New("booking reload failed")
	getCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:        1,
					JobID:     7,
					ClientID:  5,
					CleanerID: 8,
					Status:    "completed",
				}, nil
			}

			return nil, expectedErr
		},
		closeWithTransactionFn: func(ctx context.Context, transaction CloseBookingTransaction) error {
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	booking, err := service.Close(
		context.Background(),
		1,
		5,
		"client",
		CloseBookingRequest{
			ClientRating:   5,
			ClosureComment: "Everything went well",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID to be called twice, got %d", getCalls)
	}
}

func TestService_ReportNoShow_Success(t *testing.T) {
	scheduledAt := time.Now().Add(-30 * time.Minute)
	getCalls := 0
	reportCalled := false

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if id != 10 {
				t.Fatalf("expected booking ID 10, got %d", id)
			}

			if getCalls == 1 {
				return &Booking{
					ID:           10,
					ClientID:     5,
					CleanerID:    8,
					Status:       "confirmed",
					ScheduledAt:  &scheduledAt,
					NoShowStatus: "none",
				}, nil
			}

			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				ScheduledAt:  &scheduledAt,
				NoShowStatus: "reported",
				NoShowReason: "Cleaner has not arrived",
			}, nil
		},
		reportNoShowFn: func(
			ctx context.Context,
			bookingID uint,
			reportedBy uint,
			reason string,
		) error {
			reportCalled = true

			if bookingID != 10 {
				t.Fatalf("expected booking ID 10, got %d", bookingID)
			}

			if reportedBy != 5 {
				t.Fatalf("expected reporter ID 5, got %d", reportedBy)
			}

			if reason != "Cleaner has not arrived" {
				t.Fatalf("unexpected reason %q", reason)
			}

			return nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReportNoShow(
		context.Background(),
		10,
		5,
		"client",
		ReportNoShowRequest{
			Reason: "  Cleaner has not arrived  ",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.NoShowStatus != "reported" {
		t.Fatalf(
			"expected reported status, got %q",
			booking.NoShowStatus,
		)
	}

	if !reportCalled {
		t.Fatal("expected ReportNoShow repository method to be called")
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID twice, got %d", getCalls)
	}
}

func TestService_ReportNoShow_TooEarly(t *testing.T) {
	scheduledAt := time.Now().Add(-5 * time.Minute)
	reportCalled := false

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				ScheduledAt:  &scheduledAt,
				NoShowStatus: "none",
			}, nil
		},
		reportNoShowFn: func(
			ctx context.Context,
			bookingID uint,
			reportedBy uint,
			reason string,
		) error {
			reportCalled = true
			return nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReportNoShow(
		context.Background(),
		10,
		5,
		"client",
		ReportNoShowRequest{
			Reason: "Cleaner has not arrived",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowTooEarly) {
		t.Fatalf("expected ErrNoShowTooEarly, got %v", err)
	}

	if reportCalled {
		t.Fatal("repository ReportNoShow should not be called")
	}
}

func TestService_ReportNoShow_Forbidden(t *testing.T) {
	scheduledAt := time.Now().Add(-30 * time.Minute)

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				ScheduledAt:  &scheduledAt,
				NoShowStatus: "none",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReportNoShow(
		context.Background(),
		10,
		77,
		"client",
		ReportNoShowRequest{
			Reason: "Cleaner has not arrived",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_ReportNoShow_InvalidStatus(t *testing.T) {
	scheduledAt := time.Now().Add(-30 * time.Minute)

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "in_progress",
				ScheduledAt:  &scheduledAt,
				NoShowStatus: "none",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReportNoShow(
		context.Background(),
		10,
		5,
		"client",
		ReportNoShowRequest{
			Reason: "Cleaner has not arrived",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidStatus) {
		t.Fatalf("expected ErrInvalidStatus, got %v", err)
	}
}

func TestService_ReportNoShow_AlreadyReported(t *testing.T) {
	scheduledAt := time.Now().Add(-30 * time.Minute)
	reportCalled := false

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				ScheduledAt:  &scheduledAt,
				NoShowStatus: "reported",
			}, nil
		},
		reportNoShowFn: func(
			context.Context,
			uint,
			uint,
			string,
		) error {
			reportCalled = true
			return nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReportNoShow(
		context.Background(),
		10,
		5,
		"client",
		ReportNoShowRequest{
			Reason: "Cleaner has not arrived",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowAlreadyReported) {
		t.Fatalf(
			"expected ErrNoShowAlreadyReported, got %v",
			err,
		)
	}

	if reportCalled {
		t.Fatal("repository ReportNoShow should not be called")
	}
}

func TestService_ReportNoShow_RepositoryError(t *testing.T) {
	scheduledAt := time.Now().Add(-30 * time.Minute)
	expectedErr := errors.New("report failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				ScheduledAt:  &scheduledAt,
				NoShowStatus: "none",
			}, nil
		},
		reportNoShowFn: func(
			context.Context,
			uint,
			uint,
			string,
		) error {
			return expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReportNoShow(
		context.Background(),
		10,
		5,
		"client",
		ReportNoShowRequest{
			Reason: "Cleaner has not arrived",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_RespondToNoShow_Success(t *testing.T) {
	getCalls := 0
	responseCalled := false

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:           10,
					ClientID:     5,
					CleanerID:    8,
					Status:       "confirmed",
					NoShowStatus: "reported",
				}, nil
			}

			return &Booking{
				ID:             10,
				ClientID:       5,
				CleanerID:      8,
				Status:         "confirmed",
				NoShowStatus:   "disputed",
				NoShowResponse: "I was at the property",
			}, nil
		},
		respondToNoShowFn: func(
			ctx context.Context,
			bookingID uint,
			response string,
		) error {
			responseCalled = true

			if bookingID != 10 {
				t.Fatalf("expected booking ID 10, got %d", bookingID)
			}

			if response != "I was at the property" {
				t.Fatalf("unexpected response %q", response)
			}

			return nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.RespondToNoShow(
		context.Background(),
		10,
		8,
		"cleaner",
		RespondToNoShowRequest{
			Response: "  I was at the property  ",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.NoShowStatus != "disputed" {
		t.Fatalf(
			"expected disputed status, got %q",
			booking.NoShowStatus,
		)
	}

	if !responseCalled {
		t.Fatal("expected RespondToNoShow repository call")
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID twice, got %d", getCalls)
	}
}

func TestService_RespondToNoShow_Forbidden(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				NoShowStatus: "reported",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.RespondToNoShow(
		context.Background(),
		10,
		55,
		"cleaner",
		RespondToNoShowRequest{
			Response: "I attended",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}
}

func TestService_RespondToNoShow_NotReported(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				NoShowStatus: "none",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.RespondToNoShow(
		context.Background(),
		10,
		8,
		"cleaner",
		RespondToNoShowRequest{
			Response: "I attended",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowNotReported) {
		t.Fatalf(
			"expected ErrNoShowNotReported, got %v",
			err,
		)
	}
}

func TestService_RespondToNoShow_AlreadyReviewed(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				NoShowStatus: "confirmed",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.RespondToNoShow(
		context.Background(),
		10,
		8,
		"cleaner",
		RespondToNoShowRequest{
			Response: "I attended",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowAlreadyReviewed) {
		t.Fatalf(
			"expected ErrNoShowAlreadyReviewed, got %v",
			err,
		)
	}
}

func TestService_RespondToNoShow_ResponseExists(t *testing.T) {
	respondedAt := time.Now()

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:                10,
				ClientID:          5,
				CleanerID:         8,
				NoShowStatus:      "disputed",
				NoShowRespondedAt: &respondedAt,
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.RespondToNoShow(
		context.Background(),
		10,
		8,
		"cleaner",
		RespondToNoShowRequest{
			Response: "Another response",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowResponseExists) {
		t.Fatalf(
			"expected ErrNoShowResponseExists, got %v",
			err,
		)
	}
}

func TestService_ReviewNoShow_ConfirmedSuccess(t *testing.T) {
	getCalls := 0
	reviewCalled := false
	countCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:           10,
					ClientID:     5,
					CleanerID:    8,
					Status:       "confirmed",
					NoShowStatus: "disputed",
				}, nil
			}

			return &Booking{
				ID:                 10,
				ClientID:           5,
				CleanerID:          8,
				Status:             "cancelled",
				NoShowStatus:       "confirmed",
				CancellationReason: "Confirmed cleaner no-show",
			}, nil
		},
		reviewNoShowFn: func(
			ctx context.Context,
			bookingID uint,
			reviewedBy uint,
			decision string,
			note string,
		) error {
			reviewCalled = true

			if bookingID != 10 {
				t.Fatalf("expected booking ID 10, got %d", bookingID)
			}

			if reviewedBy != 99 {
				t.Fatalf("expected reviewer ID 99, got %d", reviewedBy)
			}

			if decision != "confirmed" {
				t.Fatalf(
					"expected confirmed decision, got %q",
					decision,
				)
			}

			if note != "Evidence supports client report" {
				t.Fatalf("unexpected note %q", note)
			}

			return nil
		},
		countConfirmedNoShowsFn: func(
			ctx context.Context,
			cleanerID uint,
			since time.Time,
		) (int, error) {
			countCalls++

			if cleanerID != 8 {
				t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
			}

			return 1, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	refreshCalls := 0

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++

		if !reviewCalled {
			t.Fatal("reputation refreshed before confirmation was saved")
		}

		if cleanerID != 8 {
			t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
		}

		return nil
	})
	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "  CONFIRMED  ",
			Note:     "  Evidence supports client report  ",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.NoShowStatus != "confirmed" {
		t.Fatalf(
			"expected confirmed no-show, got %q",
			booking.NoShowStatus,
		)
	}

	if booking.Status != "cancelled" {
		t.Fatalf(
			"expected booking cancelled, got %q",
			booking.Status,
		)
	}

	if !reviewCalled {
		t.Fatal("expected ReviewNoShow repository call")
	}

	if refreshCalls != 1 {
		t.Fatalf("expected 1 reputation refresh, got %d", refreshCalls)
	}
	if countCalls != 2 {
		t.Fatalf(
			"expected confirmed no-show count twice, got %d",
			countCalls,
		)
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID twice, got %d", getCalls)
	}
}

func TestService_ReviewNoShow_RejectedSuccess(t *testing.T) {
	getCalls := 0
	reviewCalled := false
	countCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			getCalls++

			if getCalls == 1 {
				return &Booking{
					ID:           10,
					ClientID:     5,
					CleanerID:    8,
					Status:       "confirmed",
					NoShowStatus: "disputed",
				}, nil
			}

			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				NoShowStatus: "rejected",
			}, nil
		},
		reviewNoShowFn: func(
			ctx context.Context,
			bookingID uint,
			reviewedBy uint,
			decision string,
			note string,
		) error {
			reviewCalled = true

			if decision != "rejected" {
				t.Fatalf(
					"expected rejected decision, got %q",
					decision,
				)
			}

			return nil
		},
		countConfirmedNoShowsFn: func(
			context.Context,
			uint,
			time.Time,
		) (int, error) {
			countCalls++
			return 0, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	refreshCalls := 0

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++
		return nil
	})
	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "rejected",
			Note:     "Cleaner supplied evidence",
		},
	)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if booking == nil {
		t.Fatal("expected booking")
	}

	if booking.NoShowStatus != "rejected" {
		t.Fatalf(
			"expected rejected status, got %q",
			booking.NoShowStatus,
		)
	}

	if !reviewCalled {
		t.Fatal("expected ReviewNoShow repository call")
	}

	if refreshCalls != 0 {
		t.Fatalf("rejected no-show must not refresh reputation, got %d calls", refreshCalls)
	}
	if countCalls != 0 {
		t.Fatalf(
			"expected no reliability count for rejected report, got %d",
			countCalls,
		)
	}

	if getCalls != 2 {
		t.Fatalf("expected GetByID twice, got %d", getCalls)
	}
}

func TestService_ReviewNoShow_ReputationRefreshFailure(t *testing.T) {
	reviewSaved := false
	refreshCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			if !reviewSaved {
				return &Booking{
					ID:           10,
					ClientID:     5,
					CleanerID:    8,
					Status:       "confirmed",
					NoShowStatus: "disputed",
				}, nil
			}

			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "cancelled",
				NoShowStatus: "confirmed",
			}, nil
		},
		reviewNoShowFn: func(
			ctx context.Context,
			bookingID uint,
			reviewedBy uint,
			decision string,
			note string,
		) error {
			if decision != "confirmed" {
				t.Fatalf("expected confirmed decision, got %q", decision)
			}

			reviewSaved = true
			return nil
		},
		countConfirmedNoShowsFn: func(
			ctx context.Context,
			cleanerID uint,
			since time.Time,
		) (int, error) {
			return 1, nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)

	service.SetReputationRefresher(func(ctx context.Context, cleanerID uint) error {
		refreshCalls++

		if !reviewSaved {
			t.Fatal("reputation refreshed before no-show confirmation was saved")
		}

		if cleanerID != 8 {
			t.Fatalf("expected cleaner ID 8, got %d", cleanerID)
		}

		return errors.New("reputation database unavailable")
	})

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "confirmed",
			Note:     "Evidence verified",
		},
	)

	if err != nil {
		t.Fatalf("confirmation must succeed despite reputation refresh failure: %v", err)
	}

	if booking == nil {
		t.Fatal("expected confirmed booking")
	}

	if booking.NoShowStatus != "confirmed" {
		t.Fatalf("expected confirmed no-show, got %q", booking.NoShowStatus)
	}

	if booking.Status != "cancelled" {
		t.Fatalf("expected cancelled booking, got %q", booking.Status)
	}

	if !reviewSaved {
		t.Fatal("expected admin decision to be saved")
	}

	if refreshCalls != 1 {
		t.Fatalf("expected one reputation refresh attempt, got %d", refreshCalls)
	}
}
func TestService_ReviewNoShow_NonAdminForbidden(t *testing.T) {
	reviewCalled := false

	repo := &mockRepository{
		reviewNoShowFn: func(
			context.Context,
			uint,
			uint,
			string,
			string,
		) error {
			reviewCalled = true
			return nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		5,
		"client",
		ReviewNoShowRequest{
			Decision: "confirmed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrForbidden) {
		t.Fatalf("expected ErrForbidden, got %v", err)
	}

	if reviewCalled {
		t.Fatal("repository ReviewNoShow should not be called")
	}
}

func TestService_ReviewNoShow_InvalidDecision(t *testing.T) {
	service := NewService(
		&mockRepository{},
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "maybe",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrInvalidNoShowDecision) {
		t.Fatalf(
			"expected ErrInvalidNoShowDecision, got %v",
			err,
		)
	}
}

func TestService_ReviewNoShow_NotReported(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				NoShowStatus: "none",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "confirmed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowNotReported) {
		t.Fatalf(
			"expected ErrNoShowNotReported, got %v",
			err,
		)
	}
}

func TestService_ReviewNoShow_AlreadyReviewed(t *testing.T) {
	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "cancelled",
				NoShowStatus: "confirmed",
			}, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "confirmed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, ErrNoShowAlreadyReviewed) {
		t.Fatalf(
			"expected ErrNoShowAlreadyReviewed, got %v",
			err,
		)
	}
}

func TestService_ReviewNoShow_RepositoryError(t *testing.T) {
	expectedErr := errors.New("review failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				NoShowStatus: "reported",
			}, nil
		},
		reviewNoShowFn: func(
			context.Context,
			uint,
			uint,
			string,
			string,
		) error {
			return expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "confirmed",
			Note:     "Reviewed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_ReviewNoShow_Count90DaysError(t *testing.T) {
	expectedErr := errors.New("count failed")

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				NoShowStatus: "reported",
			}, nil
		},
		reviewNoShowFn: func(
			context.Context,
			uint,
			uint,
			string,
			string,
		) error {
			return nil
		},
		countConfirmedNoShowsFn: func(
			context.Context,
			uint,
			time.Time,
		) (int, error) {
			return 0, expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "confirmed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}
}

func TestService_ReviewNoShow_CountSixMonthsError(t *testing.T) {
	expectedErr := errors.New("six month count failed")
	countCalls := 0

	repo := &mockRepository{
		getByIDFn: func(ctx context.Context, id uint) (*Booking, error) {
			return &Booking{
				ID:           10,
				ClientID:     5,
				CleanerID:    8,
				Status:       "confirmed",
				NoShowStatus: "reported",
			}, nil
		},
		reviewNoShowFn: func(
			context.Context,
			uint,
			uint,
			string,
			string,
		) error {
			return nil
		},
		countConfirmedNoShowsFn: func(
			context.Context,
			uint,
			time.Time,
		) (int, error) {
			countCalls++

			if countCalls == 1 {
				return 2, nil
			}

			return 0, expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	booking, err := service.ReviewNoShow(
		context.Background(),
		10,
		99,
		"admin",
		ReviewNoShowRequest{
			Decision: "confirmed",
		},
	)

	if booking != nil {
		t.Fatalf("expected nil booking, got %+v", booking)
	}

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected %v, got %v", expectedErr, err)
	}

	if countCalls != 2 {
		t.Fatalf("expected two count calls, got %d", countCalls)
	}
}

func TestService_ProcessBookingReminders_24HourReminder(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledAt := now.Add(20 * time.Hour)

	var sentTo []uint
	var dedupeKeys []string
	markCalled := false

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			gotNow time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			if !gotNow.Equal(now) {
				t.Fatalf(
					"expected now %v, got %v",
					now,
					gotNow,
				)
			}

			expectedHorizon := now.Add(24 * time.Hour)

			if !horizon.Equal(expectedHorizon) {
				t.Fatalf(
					"expected horizon %v, got %v",
					expectedHorizon,
					horizon,
				)
			}

			return []Booking{
				{
					ID:          10,
					ClientID:    5,
					CleanerID:   8,
					Status:      "confirmed",
					ScheduledAt: &scheduledAt,
				},
			}, nil
		},

		mark24HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			markCalled = true

			if bookingID != 10 {
				t.Fatalf(
					"expected booking ID 10, got %d",
					bookingID,
				)
			}

			if !sentAt.Equal(now) {
				t.Fatalf(
					"expected sentAt %v, got %v",
					now,
					sentAt,
				)
			}

			return nil
		},
	}

	notificationRepo := &mockReminderNotificationRepository{
		createOnceFn: func(
			ctx context.Context,
			notification *notificationsdomain.Notification,
			dedupeKey string,
		) (bool, error) {
			sentTo = append(
				sentTo,
				notification.UserID,
			)

			dedupeKeys = append(
				dedupeKeys,
				dedupeKey,
			)

			if notification.Type != "booking_reminder" {
				t.Fatalf(
					"expected booking_reminder type, got %q",
					notification.Type,
				)
			}

			if notification.Title != "Booking reminder" {
				t.Fatalf(
					"unexpected title %q",
					notification.Title,
				)
			}

			return true, nil
		},
	}

	notificationService := notificationsdomain.NewService(
		notificationRepo,
	)

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		notificationService,
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if len(sentTo) != 2 {
		t.Fatalf(
			"expected 2 notifications, got %d",
			len(sentTo),
		)
	}

	if sentTo[0] != 5 || sentTo[1] != 8 {
		t.Fatalf(
			"expected client 5 and cleaner 8, got %v",
			sentTo,
		)
	}

	if len(dedupeKeys) != 2 {
		t.Fatalf(
			"expected 2 dedupe keys, got %d",
			len(dedupeKeys),
		)
	}

	if dedupeKeys[0] != "booking_reminder:24h:10:5" {
		t.Fatalf(
			"unexpected client dedupe key %q",
			dedupeKeys[0],
		)
	}

	if dedupeKeys[1] != "booking_reminder:24h:10:8" {
		t.Fatalf(
			"unexpected cleaner dedupe key %q",
			dedupeKeys[1],
		)
	}

	if !markCalled {
		t.Fatal(
			"expected 24-hour reminder to be marked sent",
		)
	}
}

func TestService_ProcessBookingReminders_2HourReminder(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledAt := now.Add(90 * time.Minute)

	notificationCalls := 0
	mark2HourCalled := false
	mark24HourCalled := false

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			now time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			return []Booking{
				{
					ID:          11,
					ClientID:    5,
					CleanerID:   8,
					Status:      "confirmed",
					ScheduledAt: &scheduledAt,
				},
			}, nil
		},

		mark24HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			mark24HourCalled = true
			return nil
		},

		mark2HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			mark2HourCalled = true

			if bookingID != 11 {
				t.Fatalf(
					"expected booking ID 11, got %d",
					bookingID,
				)
			}

			return nil
		},
	}

	notificationRepo := &mockReminderNotificationRepository{
		createOnceFn: func(
			ctx context.Context,
			notification *notificationsdomain.Notification,
			dedupeKey string,
		) (bool, error) {
			notificationCalls++

			if notification.Title != "Booking starts soon" {
				t.Fatalf(
					"unexpected title %q",
					notification.Title,
				)
			}

			expectedClientKey :=
				"booking_reminder:2h:11:5"

			expectedCleanerKey :=
				"booking_reminder:2h:11:8"

			if dedupeKey != expectedClientKey &&
				dedupeKey != expectedCleanerKey {
				t.Fatalf(
					"unexpected dedupe key %q",
					dedupeKey,
				)
			}

			return true, nil
		},
	}

	notificationService := notificationsdomain.NewService(
		notificationRepo,
	)

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		notificationService,
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if notificationCalls != 2 {
		t.Fatalf(
			"expected 2 notifications, got %d",
			notificationCalls,
		)
	}

	if !mark2HourCalled {
		t.Fatal(
			"expected 2-hour reminder to be marked sent",
		)
	}

	if mark24HourCalled {
		t.Fatal(
			"did not expect 24-hour reminder to be marked",
		)
	}
}

func TestService_ProcessBookingReminders_Inside2HoursDoesNotSend24HourReminder(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledAt := now.Add(45 * time.Minute)

	var dedupeKeys []string

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			now time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			return []Booking{
				{
					ID:          12,
					ClientID:    20,
					CleanerID:   30,
					Status:      "confirmed",
					ScheduledAt: &scheduledAt,
				},
			}, nil
		},

		mark2HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			return nil
		},
	}

	notificationRepo := &mockReminderNotificationRepository{
		createOnceFn: func(
			ctx context.Context,
			notification *notificationsdomain.Notification,
			dedupeKey string,
		) (bool, error) {
			dedupeKeys = append(
				dedupeKeys,
				dedupeKey,
			)

			return true, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		notificationsdomain.NewService(
			notificationRepo,
		),
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if len(dedupeKeys) != 2 {
		t.Fatalf(
			"expected 2 reminder notifications, got %d",
			len(dedupeKeys),
		)
	}

	for _, key := range dedupeKeys {
		if key == "booking_reminder:24h:12:20" ||
			key == "booking_reminder:24h:12:30" {
			t.Fatalf(
				"unexpected 24-hour reminder %q",
				key,
			)
		}
	}
}

func TestService_ProcessBookingReminders_AlreadySentIsSkipped(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledAt := now.Add(10 * time.Hour)
	alreadySentAt := now.Add(-time.Hour)

	notificationCalls := 0
	markCalls := 0

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			now time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			return []Booking{
				{
					ID:                13,
					ClientID:          5,
					CleanerID:         8,
					Status:            "confirmed",
					ScheduledAt:       &scheduledAt,
					Reminder24hSentAt: &alreadySentAt,
				},
			}, nil
		},

		mark24HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			markCalls++
			return nil
		},
	}

	notificationRepo := &mockReminderNotificationRepository{
		createOnceFn: func(
			ctx context.Context,
			notification *notificationsdomain.Notification,
			dedupeKey string,
		) (bool, error) {
			notificationCalls++
			return true, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		notificationsdomain.NewService(
			notificationRepo,
		),
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if notificationCalls != 0 {
		t.Fatalf(
			"expected no notifications, got %d",
			notificationCalls,
		)
	}

	if markCalls != 0 {
		t.Fatalf(
			"expected no mark calls, got %d",
			markCalls,
		)
	}
}

func TestService_ProcessBookingReminders_NotificationErrorDoesNotMarkSent(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledAt := now.Add(18 * time.Hour)

	expectedErr := errors.New(
		"notification insert failed",
	)

	notificationCalls := 0
	markCalled := false

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			now time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			return []Booking{
				{
					ID:          14,
					ClientID:    5,
					CleanerID:   8,
					Status:      "confirmed",
					ScheduledAt: &scheduledAt,
				},
			}, nil
		},

		mark24HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			markCalled = true
			return nil
		},
	}

	notificationRepo := &mockReminderNotificationRepository{
		createOnceFn: func(
			ctx context.Context,
			notification *notificationsdomain.Notification,
			dedupeKey string,
		) (bool, error) {
			notificationCalls++

			if notificationCalls == 2 {
				return false, expectedErr
			}

			return true, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		notificationsdomain.NewService(
			notificationRepo,
		),
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}

	if markCalled {
		t.Fatal(
			"reminder must not be marked sent when a recipient notification fails",
		)
	}
}

func TestService_ProcessBookingReminders_ListRepositoryError(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	expectedErr := errors.New(
		"booking query failed",
	)

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			now time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			return nil, expectedErr
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		nil,
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected %v, got %v",
			expectedErr,
			err,
		)
	}
}

func TestService_ProcessBookingReminders_DuplicateNotificationsStillMarkSent(t *testing.T) {
	now := time.Date(
		2026,
		time.September,
		14,
		12,
		0,
		0,
		0,
		time.UTC,
	)

	scheduledAt := now.Add(12 * time.Hour)

	notificationCalls := 0
	markCalled := false

	repo := &mockRepository{
		listUpcomingForRemindersFn: func(
			ctx context.Context,
			now time.Time,
			horizon time.Time,
		) ([]Booking, error) {
			return []Booking{
				{
					ID:          15,
					ClientID:    5,
					CleanerID:   8,
					Status:      "confirmed",
					ScheduledAt: &scheduledAt,
				},
			}, nil
		},

		mark24HourReminderSentFn: func(
			ctx context.Context,
			bookingID uint,
			sentAt time.Time,
		) error {
			markCalled = true

			if bookingID != 15 {
				t.Fatalf(
					"expected booking ID 15, got %d",
					bookingID,
				)
			}

			return nil
		},
	}

	notificationRepo := &mockReminderNotificationRepository{
		createOnceFn: func(
			ctx context.Context,
			notification *notificationsdomain.Notification,
			dedupeKey string,
		) (bool, error) {
			notificationCalls++

			// false + nil means this exact notification
			// already exists. That is still a successful
			// reminder outcome.
			return false, nil
		},
	}

	service := NewService(
		repo,
		nil,
		nil,
		nil,
		nil,
		nil,
		notificationsdomain.NewService(
			notificationRepo,
		),
	)

	err := service.ProcessBookingReminders(
		context.Background(),
		now,
	)
	if err != nil {
		t.Fatalf(
			"unexpected error: %v",
			err,
		)
	}

	if notificationCalls != 2 {
		t.Fatalf(
			"expected both recipient dedupe checks, got %d",
			notificationCalls,
		)
	}

	if !markCalled {
		t.Fatal(
			"expected booking reminder to be marked sent after duplicate-safe notifications",
		)
	}
}

func (m *mockBookingCompanyAttribution) GetJobAttribution(
	ctx context.Context,
	jobID uint,
	clientID uint,
	authorizer BookingPropertyAuthorizer,
) (*BookingJobAttribution, error) {
	companyID, err := m.GetHiringCompanyID(
		ctx,
		jobID,
		clientID,
	)

	if err != nil {
		return nil, err
	}

	return &BookingJobAttribution{
		HiringCompanyID: companyID,
	}, nil
}

func (m *mockRepository) CompleteWithJobTransaction(
	ctx context.Context,
	bookingID uint,
	jobID uint,
	cleanerID uint,
) error {
	if err := m.Complete(ctx, bookingID, "completed"); err != nil {
		return err
	}

	return m.MarkJobCompleted(ctx, jobID)
}
