package reputation

import (
	"context"
	"errors"
	"testing"
)

type mockCredentialRepository struct {
	singleFn func(context.Context, uint) ([]CredentialEvidence, error)
	batchFn  func(context.Context, []uint) (map[uint][]CredentialEvidence, error)
}

func (m *mockCredentialRepository) GetCleanerCredentials(
	ctx context.Context,
	id uint,
) ([]CredentialEvidence, error) {
	if m.singleFn != nil {
		return m.singleFn(ctx, id)
	}
	return nil, nil
}

func (m *mockCredentialRepository) GetCleanerCredentialsBatch(
	ctx context.Context,
	ids []uint,
) (map[uint][]CredentialEvidence, error) {
	if m.batchFn != nil {
		return m.batchFn(ctx, ids)
	}
	return nil, nil
}

func TestCleanerCredentialServiceIntegration(t *testing.T) {
	ctx := context.Background()

	credentials := &mockCredentialRepository{
		singleFn: func(_ context.Context, id uint) ([]CredentialEvidence, error) {
			if id != 10 {
				t.Fatalf("unexpected cleaner ID: %d", id)
			}
			return []CredentialEvidence{
				{VerificationType: "utr_check", Status: "approved"},
				{VerificationType: "insurance", Status: "approved"},
			}, nil
		},
	}

	service := NewService(&mockRepository{}).WithCredentialRepository(credentials)
	reputation := &CleanerReputation{CleanerID: 10}

	if err := service.enrichCleanerCredentials(ctx, reputation); err != nil {
		t.Fatal(err)
	}

	if reputation.CredentialScore != 10 {
		t.Fatalf("expected 10 credential points, got %d", reputation.CredentialScore)
	}
	if reputation.CredentialScoreMax != 20 {
		t.Fatalf("expected maximum 20, got %d", reputation.CredentialScoreMax)
	}
}

func TestLeaderboardCredentialBatchIntegration(t *testing.T) {
	ctx := context.Background()
	calls := 0

	credentials := &mockCredentialRepository{
		batchFn: func(_ context.Context, ids []uint) (map[uint][]CredentialEvidence, error) {
			calls++
			if len(ids) != 2 || ids[0] != 10 || ids[1] != 20 {
				t.Fatalf("unexpected cleaner IDs: %v", ids)
			}

			return map[uint][]CredentialEvidence{
				10: {{VerificationType: "insurance", Status: "approved"}},
				20: {{VerificationType: "utr_check", Status: "approved"}},
			}, nil
		},
	}

	service := NewService(&mockRepository{}).WithCredentialRepository(credentials)
	entries := []LeaderboardEntry{
		{CleanerID: 10},
		{CleanerID: 20},
	}

	if err := service.enrichLeaderboardCredentials(ctx, entries); err != nil {
		t.Fatal(err)
	}

	if calls != 1 {
		t.Fatalf("expected one batch query, got %d", calls)
	}
	if entries[0].CredentialScore != 5 || entries[1].CredentialScore != 5 {
		t.Fatalf("unexpected scores: %d, %d",
			entries[0].CredentialScore, entries[1].CredentialScore)
	}
	if entries[0].CredentialScoreMax != 20 || entries[1].CredentialScoreMax != 20 {
		t.Fatal("incorrect credential maximum")
	}
}

func TestCredentialRepositoryErrorPropagation(t *testing.T) {
	expected := errors.New("credential database unavailable")

	credentials := &mockCredentialRepository{
		singleFn: func(context.Context, uint) ([]CredentialEvidence, error) {
			return nil, expected
		},
	}

	service := NewService(&mockRepository{}).WithCredentialRepository(credentials)

	err := service.enrichCleanerCredentials(
		context.Background(),
		&CleanerReputation{CleanerID: 10},
	)

	if !errors.Is(err, expected) {
		t.Fatalf("expected repository error, got %v", err)
	}
}
