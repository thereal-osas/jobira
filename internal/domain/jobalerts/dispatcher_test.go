package jobalerts

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/notifications"
)

type mockRadarJobSource struct {
	job *jobs.Job
	err error
}

func (m *mockRadarJobSource) GetByID(
	ctx context.Context,
	id uint,
) (*jobs.Job, error) {
	return m.job, m.err
}

type mockRadarRecipientSource struct {
	alerts []JobAlert
	err    error
}

func (m *mockRadarRecipientSource) ListActiveForMatching(
	ctx context.Context,
) ([]JobAlert, error) {
	return m.alerts, m.err
}

type mockRadarNotificationSender struct {
	keys     []string
	users    []uint
	created  map[string]bool
	failNext bool
}

func (m *mockRadarNotificationSender) CreateOnce(
	ctx context.Context,
	key string,
	req notifications.CreateNotificationsRequest,
) (*notifications.Notification, bool, error) {
	if m.failNext {
		m.failNext = false
		return nil, false, errors.New("notification unavailable")
	}

	m.keys = append(m.keys, key)
	m.users = append(m.users, req.UserID)

	if m.created == nil {
		m.created = make(map[string]bool)
	}

	if m.created[key] {
		return nil, false, nil
	}

	m.created[key] = true

	return &notifications.Notification{
		UserID: req.UserID,
	}, true, nil
}

func TestJobAlertDispatcherMatchingAndDeduplication(t *testing.T) {
	job := &jobs.Job{
		ID:       100,
		ClientID: 1,
		Title:    "Domestic Cleaner Needed",
		Location: "East London",
		JobType:  "domestic",
		Budget:   60,
		Status:   jobs.StatusOpen,
	}

	recipients := &mockRadarRecipientSource{
		alerts: []JobAlert{
			{UserID: 2, Location: "London", JobType: "domestic", IsActive: true},
			{UserID: 2, Location: "East London", JobType: "domestic", IsActive: true},
			{UserID: 3, Location: "Manchester", JobType: "domestic", IsActive: true},
			{UserID: 4, Location: "London", JobType: "commercial", IsActive: true},
			{UserID: 1, Location: "London", JobType: "domestic", IsActive: true},
			{UserID: 5, Location: "London", JobType: "domestic", IsActive: false},
			{UserID: 6, Location: "London", JobType: "domestic", MinimumBudget: 100, IsActive: true},
		},
	}

	sender := &mockRadarNotificationSender{}

	dispatcher := NewJobAlertDispatcher(
		&mockRadarJobSource{job: job},
		recipients,
		sender,
	)

	if err := dispatcher.Dispatch(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}

	if len(sender.users) != 1 || sender.users[0] != 2 {
		t.Fatalf("unexpected notification recipients: %v", sender.users)
	}

	expectedKey := "job-alert:100:2"

	if sender.keys[0] != expectedKey {
		t.Fatalf("unexpected deduplication key: %q", sender.keys[0])
	}

	if err := dispatcher.Dispatch(context.Background(), job.ID); err != nil {
		t.Fatal(err)
	}

	if len(sender.created) != 1 {
		t.Fatalf("expected one unique notification, got %d", len(sender.created))
	}
}

func TestJobAlertDispatcherClosedJob(t *testing.T) {
	sender := &mockRadarNotificationSender{}

	dispatcher := NewJobAlertDispatcher(
		&mockRadarJobSource{
			job: &jobs.Job{
				ID:     101,
				Status: jobs.StatusClosed,
			},
		},
		&mockRadarRecipientSource{},
		sender,
	)

	if err := dispatcher.Dispatch(context.Background(), 101); err != nil {
		t.Fatal(err)
	}

	if len(sender.keys) != 0 {
		t.Fatal("closed job generated notifications")
	}
}

func TestJobAlertDispatcherNotificationFailure(t *testing.T) {
	job := &jobs.Job{
		ID:       102,
		ClientID: 1,
		Title:    "Cleaner Needed",
		Location: "London",
		JobType:  "domestic",
		Status:   jobs.StatusOpen,
	}

	sender := &mockRadarNotificationSender{
		failNext: true,
	}

	dispatcher := NewJobAlertDispatcher(
		&mockRadarJobSource{job: job},
		&mockRadarRecipientSource{
			alerts: []JobAlert{
				{
					UserID:   2,
					Location: "London",
					JobType:  "domestic",
					IsActive: true,
				},
			},
		},
		sender,
	)

	err := dispatcher.Dispatch(context.Background(), job.ID)
	if err == nil {
		t.Fatal("expected notification failure")
	}

	if err := dispatcher.Dispatch(context.Background(), job.ID); err != nil {
		t.Fatalf("retry failed: %v", err)
	}

	expected := fmt.Sprintf("job-alert:%d:%d", job.ID, 2)

	if len(sender.keys) != 1 || sender.keys[0] != expected {
		t.Fatalf("unexpected retry notification keys: %v", sender.keys)
	}
}

func TestJobAlertDispatcherMissingConfiguration(t *testing.T) {
	var dispatcher *JobAlertDispatcher

	err := dispatcher.Dispatch(context.Background(), 1)

	if !errors.Is(err, ErrJobAlertDispatcherNotConfigured) {
		t.Fatalf("unexpected error: %v", err)
	}
}
