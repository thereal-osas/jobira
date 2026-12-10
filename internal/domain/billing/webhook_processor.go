package billing

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"strings"
	"time"
)

var ErrWebhookEventInProgress = errors.New(
	"webhook event processing in progress",
)

type webhookEventRepository interface {
	ClaimWebhookEvent(
		ctx context.Context,
		eventID string,
		eventType string,
		token string,
	) (bool, error)

	MarkWebhookEventProcessed(
		ctx context.Context,
		eventID string,
		token string,
	) error

	MarkWebhookEventFailed(
		ctx context.Context,
		eventID string,
		token string,
	) error

	GetWebhookEventStatus(
		ctx context.Context,
		eventID string,
	) (string, error)
}

func (s *Service) processWebhookEvent(
	ctx context.Context,
	eventID string,
	eventType string,
	process func() error,
) error {
	if strings.TrimSpace(eventID) == "" ||
		strings.TrimSpace(eventType) == "" ||
		process == nil {
		return ErrWebhookInvalid
	}

	var randomBytes [32]byte

	if _, err := rand.Read(randomBytes[:]); err != nil {
		return err
	}

	token := hex.EncodeToString(randomBytes[:])

	claimed, err := s.repo.ClaimWebhookEvent(
		ctx,
		eventID,
		eventType,
		token,
	)

	if err != nil {
		return err
	}

	if !claimed {
		status, err := s.repo.GetWebhookEventStatus(
			ctx,
			eventID,
		)

		if err != nil {
			return err
		}

		if status == "processed" {
			return nil
		}

		return ErrWebhookEventInProgress
	}

	processErr := process()

	finishCtx, cancel := context.WithTimeout(
		context.WithoutCancel(ctx),
		5*time.Second,
	)
	defer cancel()

	if processErr != nil {
		finishErr := s.repo.MarkWebhookEventFailed(
			finishCtx,
			eventID,
			token,
		)

		return errors.Join(processErr, finishErr)
	}

	return s.repo.MarkWebhookEventProcessed(
		finishCtx,
		eventID,
		token,
	)
}
