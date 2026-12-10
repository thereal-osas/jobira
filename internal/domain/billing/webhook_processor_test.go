package billing

import (
	"context"
	"errors"
	"testing"
)

type webhookProcessorTestRepository struct {
	MockRepository

	status    string
	token     string
	attempts  int
	completed int
	failed    int
}

func (m *webhookProcessorTestRepository) ClaimWebhookEvent(
	ctx context.Context,
	eventID string,
	eventType string,
	token string,
) (bool, error) {
	if m.status == "processed" ||
		m.status == "processing" {
		return false, nil
	}

	m.status = "processing"
	m.token = token
	m.attempts++

	return true, nil
}

func (m *webhookProcessorTestRepository) MarkWebhookEventProcessed(
	ctx context.Context,
	eventID string,
	token string,
) error {
	if m.token != token ||
		m.status != "processing" {
		return ErrWebhookEventClaimLost
	}

	m.status = "processed"
	m.completed++

	return nil
}

func (m *webhookProcessorTestRepository) MarkWebhookEventFailed(
	ctx context.Context,
	eventID string,
	token string,
) error {
	if m.token != token ||
		m.status != "processing" {
		return ErrWebhookEventClaimLost
	}

	m.status = "failed"
	m.failed++

	return nil
}

func (m *webhookProcessorTestRepository) GetWebhookEventStatus(
	ctx context.Context,
	eventID string,
) (string, error) {
	return m.status, nil
}

func TestWebhookProcessorCompletedDuplicate(t *testing.T) {
	repo := &webhookProcessorTestRepository{}
	service := &Service{repo: repo}

	calls := 0

	process := func() error {
		calls++
		return nil
	}

	for i := 0; i < 2; i++ {
		err := service.processWebhookEvent(
			context.Background(),
			"evt_duplicate",
			"invoice.paid",
			process,
		)

		if err != nil {
			t.Fatal(err)
		}
	}

	if calls != 1 ||
		repo.completed != 1 ||
		repo.attempts != 1 {
		t.Fatalf(
			"duplicate processing: calls=%d completed=%d attempts=%d",
			calls,
			repo.completed,
			repo.attempts,
		)
	}
}

func TestWebhookProcessorInProgress(t *testing.T) {
	repo := &webhookProcessorTestRepository{
		status: "processing",
	}

	service := &Service{repo: repo}

	err := service.processWebhookEvent(
		context.Background(),
		"evt_processing",
		"invoice.paid",
		func() error {
			t.Fatal("in-progress event must not execute")
			return nil
		},
	)

	if !errors.Is(err, ErrWebhookEventInProgress) {
		t.Fatalf("expected retryable error, got %v", err)
	}

	if repo.completed != 0 {
		t.Fatal("in-progress event was marked completed")
	}
}

func TestWebhookProcessorFailedEventRetry(t *testing.T) {
	repo := &webhookProcessorTestRepository{}
	service := &Service{repo: repo}

	temporaryErr := errors.New("temporary processing failure")

	calls := 0

	process := func() error {
		calls++

		if calls == 1 {
			return temporaryErr
		}

		return nil
	}

	err := service.processWebhookEvent(
		context.Background(),
		"evt_retry",
		"invoice.paid",
		process,
	)

	if !errors.Is(err, temporaryErr) {
		t.Fatalf("expected processing error, got %v", err)
	}

	if repo.status != "failed" ||
		repo.failed != 1 ||
		repo.completed != 0 {
		t.Fatal("failed event was not recorded correctly")
	}

	err = service.processWebhookEvent(
		context.Background(),
		"evt_retry",
		"invoice.paid",
		process,
	)

	if err != nil {
		t.Fatal(err)
	}

	if calls != 2 ||
		repo.attempts != 2 ||
		repo.completed != 1 ||
		repo.status != "processed" {
		t.Fatal("failed event retry did not complete correctly")
	}
}
