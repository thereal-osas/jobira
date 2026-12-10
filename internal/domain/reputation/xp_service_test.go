package reputation

import (
	"context"
	"errors"
	"testing"
)

type mockXPRepository struct {
	awardCalls int

	awardActorType XPActorType
	awardActorID   uint
	awardEvent     XPEvent
	awardSourceKey string

	awardResult bool
	awardErr    error

	balance    *XPBalance
	balanceErr error
}

func (m *mockXPRepository) AwardXP(
	ctx context.Context,
	actorType XPActorType,
	actorID uint,
	event XPEvent,
	sourceKey string,
) (bool, error) {
	m.awardCalls++
	m.awardActorType = actorType
	m.awardActorID = actorID
	m.awardEvent = event
	m.awardSourceKey = sourceKey

	return m.awardResult, m.awardErr
}

func (m *mockXPRepository) GetXPBalance(
	ctx context.Context,
	actorType XPActorType,
	actorID uint,
) (*XPBalance, error) {
	return m.balance, m.balanceErr
}

func TestXPServiceAwardMilestone(t *testing.T) {
	repo := &mockXPRepository{
		awardResult: true,
	}

	service := NewXPService(repo)

	awarded, err := service.AwardMilestone(
		context.Background(),
		XPActorCleaner,
		15,
		XPProfileCompleted,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !awarded {
		t.Fatal("expected milestone to be awarded")
	}

	if repo.awardCalls != 1 {
		t.Fatalf(
			"expected one repository call, got %d",
			repo.awardCalls,
		)
	}

	if repo.awardSourceKey !=
		"milestone:profile_completed" {
		t.Fatalf(
			"unexpected source key: %s",
			repo.awardSourceKey,
		)
	}
}

func TestXPServiceRejectsWrongActor(t *testing.T) {
	repo := &mockXPRepository{}
	service := NewXPService(repo)

	_, err := service.AwardMilestone(
		context.Background(),
		XPActorCompany,
		4,
		XPProfileCompleted,
	)

	if !errors.Is(err, ErrXPEventActorMismatch) {
		t.Fatalf(
			"expected actor mismatch, got %v",
			err,
		)
	}

	if repo.awardCalls != 0 {
		t.Fatal("repository must not be called")
	}
}

func TestXPServiceRejectsUnknownEvent(t *testing.T) {
	repo := &mockXPRepository{}
	service := NewXPService(repo)

	_, err := service.AwardMilestone(
		context.Background(),
		XPActorCleaner,
		15,
		XPEvent("fake_reward"),
	)

	if !errors.Is(err, ErrInvalidXPEvent) {
		t.Fatalf(
			"expected invalid event, got %v",
			err,
		)
	}
}

func TestXPServiceRejectsInvalidActor(t *testing.T) {
	repo := &mockXPRepository{}
	service := NewXPService(repo)

	_, err := service.AwardMilestone(
		context.Background(),
		XPActorCleaner,
		0,
		XPFirstJob,
	)

	if !errors.Is(err, ErrInvalidXPActor) {
		t.Fatalf(
			"expected invalid actor, got %v",
			err,
		)
	}
}

func TestXPServiceDuplicateMilestone(t *testing.T) {
	repo := &mockXPRepository{
		awardResult: false,
	}

	service := NewXPService(repo)

	awarded, err := service.AwardMilestone(
		context.Background(),
		XPActorCleaner,
		15,
		XPFirstJob,
	)

	if err != nil {
		t.Fatal(err)
	}

	if awarded {
		t.Fatal("duplicate milestone must not award XP")
	}
}

func TestXPServiceRepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repo := &mockXPRepository{
		awardErr: expectedErr,
	}

	service := NewXPService(repo)

	_, err := service.AwardMilestone(
		context.Background(),
		XPActorCompany,
		4,
		XPFirstHire,
	)

	if !errors.Is(err, expectedErr) {
		t.Fatalf(
			"expected repository error, got %v",
			err,
		)
	}
}

func TestXPServiceGetProgress(t *testing.T) {
	repo := &mockXPRepository{
		balance: &XPBalance{
			ActorType: XPActorCleaner,
			ActorID:   15,
			TotalXP:   135,
			Stage:     CalculateXPStage(135),
		},
	}

	service := NewXPService(repo)

	progress, err := service.GetProgress(
		context.Background(),
		XPActorCleaner,
		15,
	)

	if err != nil {
		t.Fatal(err)
	}

	if progress.TotalXP != 135 {
		t.Fatalf(
			"expected 135 XP, got %d",
			progress.TotalXP,
		)
	}

	if progress.Stage.Name != "Silver" {
		t.Fatalf(
			"expected Silver, got %s",
			progress.Stage.Name,
		)
	}
}
