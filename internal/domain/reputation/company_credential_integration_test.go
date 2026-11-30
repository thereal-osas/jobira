package reputation

import (
	"context"
	"errors"
	"testing"
)

type mockCompanyCredentialRepository struct {
	batchFn func(context.Context, []uint) (map[uint][]CredentialEvidence, error)
}

func (m *mockCompanyCredentialRepository) GetCompanyCredentialsBatch(
	ctx context.Context,
	ids []uint,
) (map[uint][]CredentialEvidence, error) {
	if m.batchFn != nil {
		return m.batchFn(ctx, ids)
	}
	return map[uint][]CredentialEvidence{}, nil
}

func TestCompanyLeaderboardCredentialIntegration(t *testing.T) {
	company10 := uint(10)
	company20 := uint(20)
	calls := 0

	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:     company10,
				CompletedJobs: 30,
				TotalReviews:  25,
				AverageRating: 4.9,
				RepeatClients: 10,
			},
			{
				CompanyID:     company20,
				CompletedJobs: 2,
				TotalReviews:  2,
				AverageRating: 5,
			},
		},
	}

	credentials := &mockCompanyCredentialRepository{
		batchFn: func(_ context.Context, ids []uint) (map[uint][]CredentialEvidence, error) {
			calls++

			if len(ids) != 2 {
				t.Fatalf("expected two company IDs, got %v", ids)
			}

			return map[uint][]CredentialEvidence{
				company10: {
					{CompanyID: &company10, VerificationType: "business_registration", Status: "approved"},
					{CompanyID: &company10, VerificationType: "insurance", Status: "approved"},
				},
				company20: {
					{CompanyID: &company20, VerificationType: "utr_check", Status: "pending"},
				},
			}, nil
		},
	}

	service := NewCompanyLeaderboardService(repo).
		WithCredentialRepository(credentials)

	result, err := service.List(context.Background(), 20, 0)
	if err != nil {
		t.Fatal(err)
	}

	if calls != 1 {
		t.Fatalf("expected one credential batch query, got %d", calls)
	}

	if len(result.Items) != 2 {
		t.Fatalf("expected two companies, got %d", len(result.Items))
	}

	first := result.Items[0]
	second := result.Items[1]

	if first.CompanyID != company10 || first.Rank != 1 {
		t.Fatalf("unexpected ranking: %+v", first)
	}

	if first.CredentialScore != 12 || first.CredentialScoreMax != 20 {
		t.Fatalf("unexpected first company credentials: %+v", first)
	}

	if second.CredentialScore != 0 || second.CredentialScoreMax != 20 {
		t.Fatalf("unexpected second company credentials: %+v", second)
	}

	if first.ReputationScore <= second.ReputationScore {
		t.Fatal("reputation ranking changed unexpectedly")
	}
}

func TestCompanyCredentialsDoNotChangeRanking(t *testing.T) {
	company10 := uint(10)
	company20 := uint(20)

	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:     company10,
				CompletedJobs: 30,
				TotalReviews:  25,
				AverageRating: 4.9,
			},
			{
				CompanyID:     company20,
				CompletedJobs: 2,
				TotalReviews:  2,
				AverageRating: 5,
			},
		},
	}

	credentials := &mockCompanyCredentialRepository{
		batchFn: func(context.Context, []uint) (map[uint][]CredentialEvidence, error) {
			return map[uint][]CredentialEvidence{
				company20: {
					{CompanyID: &company20, VerificationType: "business_registration", Status: "approved"},
					{CompanyID: &company20, VerificationType: "insurance", Status: "approved"},
					{CompanyID: &company20, VerificationType: "utr_check", Status: "approved"},
					{CompanyID: &company20, VerificationType: "id_check", Status: "approved"},
				},
			}, nil
		},
	}

	service := NewCompanyLeaderboardService(repo).
		WithCredentialRepository(credentials)

	result, err := service.List(context.Background(), 20, 0)
	if err != nil {
		t.Fatal(err)
	}

	if result.Items[0].CompanyID != company10 {
		t.Fatal("credential points must not change reputation ranking")
	}

	if result.Items[1].CredentialScore != 20 {
		t.Fatal("expected full optional credential score")
	}
}

func TestCompanyCredentialRepositoryError(t *testing.T) {
	expected := errors.New("credential database unavailable")

	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{CompanyID: 10, CompletedJobs: 5},
		},
	}

	credentials := &mockCompanyCredentialRepository{
		batchFn: func(context.Context, []uint) (map[uint][]CredentialEvidence, error) {
			return nil, expected
		},
	}

	service := NewCompanyLeaderboardService(repo).
		WithCredentialRepository(credentials)

	_, err := service.List(context.Background(), 20, 0)

	if !errors.Is(err, expected) {
		t.Fatalf("expected credential repository error, got %v", err)
	}
}
