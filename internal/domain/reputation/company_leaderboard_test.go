package reputation

import (
	"context"
	"errors"
	"testing"
)

type mockCompanyLeaderboardRepository struct {
	entries       []CompanyLeaderboardEntry
	err           error
	requestedType string
}

func (m *mockCompanyLeaderboardRepository) ListCompanyLeaderboard(
	ctx context.Context,
) ([]CompanyLeaderboardEntry, error) {
	if m.err != nil {
		return nil, m.err
	}

	return append([]CompanyLeaderboardEntry{}, m.entries...), nil
}

func (m *mockCompanyLeaderboardRepository) ListTeamLeaderboard(
	ctx context.Context,
	accountType string,
) ([]CompanyLeaderboardEntry, error) {
	m.requestedType = accountType

	switch accountType {
	case "company", "duo", "small_team":
		return m.ListCompanyLeaderboard(ctx)
	default:
		return nil, errors.New("unsupported leaderboard account type")
	}
}

func TestCompanyLeaderboardRanksByOverallReputation(t *testing.T) {
	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:     1,
				CompanyName:   "New Cleaning Company",
				CompletedJobs: 2,
				TotalReviews:  2,
				AverageRating: 5,
			},
			{
				CompanyID:     2,
				CompanyName:   "Established Cleaning Company",
				CompletedJobs: 30,
				TotalReviews:  25,
				AverageRating: 4.8,
				RepeatClients: 8,
			},
		},
	}

	service := NewCompanyLeaderboardService(repo)

	result, err := service.List(context.Background(), 20, 0)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 2 {
		t.Fatalf("expected 2 companies, got %d", result.Total)
	}

	if result.Items[0].CompanyID != 2 {
		t.Fatalf(
			"expected established company first, got company %d",
			result.Items[0].CompanyID,
		)
	}

	if result.Items[0].Rank != 1 {
		t.Fatalf("expected rank 1, got %d", result.Items[0].Rank)
	}

	if result.Items[0].ReputationScore <= result.Items[1].ReputationScore {
		t.Fatal("higher reputation score must rank first")
	}
}

func TestCompanyLeaderboardCleanerCancellations(t *testing.T) {
	entry := CompanyLeaderboardEntry{
		CompletedJobs:        10,
		CleanerCancellations: 5,
		TotalReviews:         10,
		AverageRating:        5,
	}

	scoreCompany(&entry)

	if entry.ReliabilityScore != 67 {
		t.Fatalf(
			"expected reliability score 67, got %d",
			entry.ReliabilityScore,
		)
	}
}

func TestCompanyLeaderboardPagination(t *testing.T) {
	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{CompanyID: 1, CompletedJobs: 30},
			{CompanyID: 2, CompletedJobs: 20},
			{CompanyID: 3, CompletedJobs: 10},
		},
	}

	service := NewCompanyLeaderboardService(repo)

	result, err := service.List(context.Background(), 1, 1)
	if err != nil {
		t.Fatal(err)
	}

	if result.Total != 3 {
		t.Fatalf("expected total 3, got %d", result.Total)
	}

	if len(result.Items) != 1 {
		t.Fatalf("expected 1 item, got %d", len(result.Items))
	}

	if result.Items[0].CompanyID != 2 || result.Items[0].Rank != 2 {
		t.Fatalf("unexpected pagination result: %+v", result.Items[0])
	}
}

func TestCompanyLeaderboardRepositoryError(t *testing.T) {
	expectedErr := errors.New("database unavailable")

	repo := &mockCompanyLeaderboardRepository{
		err: expectedErr,
	}

	service := NewCompanyLeaderboardService(repo)

	_, err := service.List(context.Background(), 20, 0)

	if !errors.Is(err, expectedErr) {
		t.Fatalf("expected repository error, got %v", err)
	}
}

func TestCompanyLeaderboardNoCompletedJobs(t *testing.T) {
	entry := CompanyLeaderboardEntry{
		CompletedJobs:        0,
		CleanerCancellations: 3,
	}

	scoreCompany(&entry)

	if entry.ReputationScore != 0 || entry.ReliabilityScore != 0 {
		t.Fatalf("expected zero scores, got %+v", entry)
	}
}

func TestCompanyLeaderboardReliabilityTieBreaker(t *testing.T) {
	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:            1,
				CompanyName:          "More Reviews Lower Reliability",
				CompletedJobs:        10,
				CleanerCancellations: 10,
				TotalReviews:         20,
				AverageRating:        5,
			},
			{
				CompanyID:            2,
				CompanyName:          "Fewer Reviews Higher Reliability",
				CompletedJobs:        10,
				CleanerCancellations: 0,
				TotalReviews:         1,
				AverageRating:        3.75,
			},
		},
	}

	service := NewCompanyLeaderboardService(repo)

	result, err := service.List(context.Background(), 20, 0)
	if err != nil {
		t.Fatal(err)
	}

	if len(result.Items) != 2 {
		t.Fatalf("expected 2 companies, got %d", len(result.Items))
	}

	first := result.Items[0]
	second := result.Items[1]

	if first.ReputationScore != second.ReputationScore {
		t.Fatalf(
			"expected equal reputation scores, got %d and %d",
			first.ReputationScore,
			second.ReputationScore,
		)
	}

	if first.CompanyID != 2 {
		t.Fatalf(
			"expected higher reliability company 2 first, got company %d",
			first.CompanyID,
		)
	}

	if first.ReliabilityScore <= second.ReliabilityScore {
		t.Fatalf(
			"expected higher reliability first, got %d versus %d",
			first.ReliabilityScore,
			second.ReliabilityScore,
		)
	}
}



func TestCompanyLeaderboardService_DuoRankingAndPagination(t *testing.T) {
	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:     10,
				CompanyName:   "New Duo",
				CompletedJobs: 2,
				TotalReviews:  2,
				AverageRating: 5,
			},
			{
				CompanyID:     20,
				CompanyName:   "Established Duo",
				CompletedJobs: 30,
				TotalReviews:  25,
				AverageRating: 4.8,
				RepeatClients: 8,
			},
		},
	}

	service := NewCompanyLeaderboardService(repo)

	result, err := service.ListTeam(
		context.Background(),
		"duo",
		1,
		1,
	)
	if err != nil {
		t.Fatal(err)
	}

	if repo.requestedType != "duo" {
		t.Fatalf(
			"expected duo account type, got %q",
			repo.requestedType,
		)
	}

	if result.Total != 2 {
		t.Fatalf("expected 2 Duo accounts, got %d", result.Total)
	}

	if len(result.Items) != 1 {
		t.Fatalf("expected 1 paginated entry, got %d", len(result.Items))
	}

	if result.Items[0].CompanyID != 10 {
		t.Fatalf(
			"expected second-ranked Duo ID 10, got %d",
			result.Items[0].CompanyID,
		)
	}

	if result.Items[0].Rank != 2 {
		t.Fatalf(
			"expected global rank 2, got %d",
			result.Items[0].Rank,
		)
	}

	if result.Items[0].ReputationScore < 0 ||
		result.Items[0].ReputationScore > 100 {
		t.Fatalf(
			"reputation score outside 0-100: %d",
			result.Items[0].ReputationScore,
		)
	}
}
