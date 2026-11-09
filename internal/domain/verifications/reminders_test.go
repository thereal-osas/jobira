package verifications

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

type mockExpiringReminderRepository struct {
	*MockRepository

	expiringRequests []VerificationRequest
	expiringErr      error
}

func (m *mockExpiringReminderRepository) ListExpiringRightToWork(
	ctx context.Context,
	now time.Time,
	within time.Duration,
) ([]VerificationRequest, error) {
	if m.expiringErr != nil {
		return nil, m.expiringErr
	}
	return m.expiringRequests, nil
}

type mockReminderNotifications struct {
	keys      map[string]bool
	created   []notifications.CreateNotificationsRequest
	createErr error
}

func (m *mockReminderNotifications) CreateOnce(
	ctx context.Context,
	key string,
	req notifications.CreateNotificationsRequest,
) (*notifications.Notification, bool, error) {
	if m.createErr != nil {
		return nil, false, m.createErr
	}

	if m.keys == nil {
		m.keys = make(map[string]bool)
	}

	if m.keys[key] {
		return nil, false, nil
	}

	m.keys[key] = true
	m.created = append(m.created, req)

	return &notifications.Notification{}, true, nil
}

func reminderVerification(
	id uint,
	userID uint,
	now time.Time,
	daysUntilExpiry int,
) VerificationRequest {
	expiry := now.Add(
		time.Duration(daysUntilExpiry) * 24 * time.Hour,
	)

	return VerificationRequest{
		ID:               id,
		UserID:           userID,
		VerificationType: VerificationTypeRightToWork,
		Status:           StatusApproved,
		ExpiredAt:        &expiry,
	}
}

func TestRightToWorkReminders_CreatesReminder(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	request := reminderVerification(42, 15, now, 25)

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{request},
		},
		expiringRequests: []VerificationRequest{request},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	sent, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sent != 1 {
		t.Fatalf("expected 1 reminder, got %d", sent)
	}

	if len(notifier.created) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifier.created))
	}

	if notifier.created[0].UserID != 15 {
		t.Fatalf("expected user 15, got %d", notifier.created[0].UserID)
	}

	if notifier.created[0].Type != "right_to_work_expiry" {
		t.Fatalf("unexpected notification type: %s", notifier.created[0].Type)
	}
}

func TestRightToWorkReminders_Deduplicates(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)
	request := reminderVerification(42, 15, now, 25)

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{request},
		},
		expiringRequests: []VerificationRequest{request},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	first, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}

	second, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}

	if first != 1 || second != 0 {
		t.Fatalf("expected counts 1 and 0, got %d and %d", first, second)
	}

	if len(notifier.created) != 1 {
		t.Fatalf("expected only 1 notification, got %d", len(notifier.created))
	}
}

func TestRightToWorkReminders_SkipsSupersededApproval(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

	oldRequest := reminderVerification(42, 15, now, 7)
	newRequest := reminderVerification(43, 15, now, 365)

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{
				oldRequest,
				newRequest,
			},
		},
		expiringRequests: []VerificationRequest{oldRequest},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	sent, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}

	if sent != 0 {
		t.Fatalf("expected no reminder, got %d", sent)
	}
}

func TestRightToWorkReminders_NoExpiry(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

	request := VerificationRequest{
		ID:               42,
		UserID:           15,
		VerificationType: VerificationTypeRightToWork,
		Status:           StatusApproved,
	}

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{request},
		},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	sent, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}

	if sent != 0 || len(notifier.created) != 0 {
		t.Fatal("permanent verification should not trigger reminders")
	}
}

func TestRightToWorkReminders_RepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{},
		expiringErr:    expectedErr,
	}

	service := NewRightToWorkReminderService(
		repo,
		&mockReminderNotifications{},
	)

	_, err := service.Run(context.Background(), time.Now())

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestRightToWorkReminders_NotificationError(t *testing.T) {
	now := time.Now()
	request := reminderVerification(42, 15, now, 7)
	expectedErr := errors.New("notification unavailable")

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{request},
		},
		expiringRequests: []VerificationRequest{request},
	}

	notifier := &mockReminderNotifications{
		createErr: expectedErr,
	}

	service := NewRightToWorkReminderService(repo, notifier)

	_, err := service.Run(context.Background(), now)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected notification error, got %v", err)
	}
}

func TestRightToWorkReminders_SkipsLongerApprovalWithLowerID(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

	expiring := reminderVerification(42, 15, now, 7)
	longerApproval := reminderVerification(10, 15, now, 365)

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{
				expiring,
				longerApproval,
			},
		},
		expiringRequests: []VerificationRequest{expiring},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	sent, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sent != 0 {
		t.Fatalf("expected 0 reminders, got %d", sent)
	}

	if len(notifier.created) != 0 {
		t.Fatalf(
			"expected no notifications, got %d",
			len(notifier.created),
		)
	}
}

func TestRightToWorkReminders_MultipleExpiringApprovals(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

	older := reminderVerification(42, 15, now, 7)
	longer := reminderVerification(43, 15, now, 25)

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{
				older,
				longer,
			},
		},
		expiringRequests: []VerificationRequest{
			older,
			longer,
		},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	sent, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sent != 1 {
		t.Fatalf("expected 1 reminder, got %d", sent)
	}

	if len(notifier.created) != 1 {
		t.Fatalf("expected 1 notification, got %d", len(notifier.created))
	}

	if notifier.created[0].UserID != 15 {
		t.Fatalf("expected user 15, got %d", notifier.created[0].UserID)
	}
}

func TestRightToWorkReminders_SkipsPermanentReplacement(t *testing.T) {
	now := time.Date(2026, 10, 22, 12, 0, 0, 0, time.UTC)

	expiring := reminderVerification(42, 15, now, 7)

	permanent := VerificationRequest{
		ID:               43,
		UserID:           15,
		VerificationType: VerificationTypeRightToWork,
		Status:           StatusApproved,
		ExpiredAt:        nil,
	}

	repo := &mockExpiringReminderRepository{
		MockRepository: &MockRepository{
			requests: []VerificationRequest{
				expiring,
				permanent,
			},
		},
		expiringRequests: []VerificationRequest{
			expiring,
		},
	}

	notifier := &mockReminderNotifications{}
	service := NewRightToWorkReminderService(repo, notifier)

	sent, err := service.Run(context.Background(), now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if sent != 0 {
		t.Fatalf("expected no reminders, got %d", sent)
	}

	if len(notifier.created) != 0 {
		t.Fatalf("expected no notifications, got %d", len(notifier.created))
	}
}
