package reputation

import (
	"context"
	"math"
	"sort"
	"time"
)

type CompanyLeaderboardEntry struct {
	LifetimeXP               int64   `json:"lifetime_xp"`
	ReferralPoints           int64   `json:"referral_points"`
	Rank                     int     `json:"rank"`
	CompanyID                uint    `json:"company_id"`
	CompanyName              string  `json:"company_name"`
	CompletedJobs            int     `json:"completed_jobs"`
	CleanerCancellations     int     `json:"cleaner_cancellations"`
	TotalReviews             int     `json:"total_reviews"`
	AverageRating            float64 `json:"average_rating"`
	RepeatClients            int     `json:"repeat_clients"`
	RecommendationPercentage int     `json:"recommendation_percentage"`
	ReliabilityScore         int     `json:"reliability_score"`
	ReputationScore          int     `json:"reputation_score"`
	CredentialScore          int     `json:"credential_score"`
	CredentialScoreMax       int     `json:"credential_score_max"`
}

type CompanyLeaderboardResponse struct {
	Items  []CompanyLeaderboardEntry `json:"items"`
	Total  int                       `json:"total"`
	Limit  int                       `json:"limit"`
	Offset int                       `json:"offset"`
}

type CompanyLeaderBoardRepository interface {
	ListCompanyLeaderboard(ctx context.Context) ([]CompanyLeaderboardEntry, error)
	ListTeamLeaderboard(ctx context.Context, accountType string) ([]CompanyLeaderboardEntry, error)
}

type CompanyCredentialRepository interface {
	GetCompanyCredentialsBatch(
		ctx context.Context,
		companyIDs []uint,
	) (map[uint][]CredentialEvidence, error)
}

type CompanyLeaderboardService struct {
	repo        CompanyLeaderBoardRepository
	credentials CompanyCredentialRepository
}

func (s *CompanyLeaderboardService) WithCredentialRepository(
	repo CompanyCredentialRepository,
) *CompanyLeaderboardService {
	s.credentials = repo
	return s
}

func NewCompanyLeaderboardService(
	repo CompanyLeaderBoardRepository,
) *CompanyLeaderboardService {
	return &CompanyLeaderboardService{repo: repo}
}

// Company reputation is calculated independently of individual
// cleaner reputation.
//
// Weights:
// Customer rating: 40
// Completed-work track record: 25
// Provider reliability: 20
// Returning-client rate: 15
func scoreCompany(e *CompanyLeaderboardEntry) {
	if e.CompletedJobs == 0 {
		e.ReliabilityScore = 0
		e.ReputationScore = 0
		return
	}

	eligible := e.CompletedJobs + e.CleanerCancellations

	reliability := 100.0 *
		float64(e.CompletedJobs) /
		float64(eligible)

	e.ReliabilityScore = clampCompanyScore(reliability)

	rating := 0.0
	if e.TotalReviews > 0 {
		rating = 40.0 *
			math.Max(0, math.Min(e.AverageRating, 5)) / 5.0
	}

	volume := 25.0 *
		math.Min(float64(e.CompletedJobs)/25.0, 1)

	repeat := 15.0 *
		math.Min(
			float64(e.RepeatClients)/float64(e.CompletedJobs),
			1,
		)

	e.ReputationScore = clampCompanyScore(
		rating +
			volume +
			20.0*reliability/100.0 +
			repeat,
	)
}

func clampCompanyScore(v float64) int {
	return int(math.Round(math.Max(0, math.Min(100, v))))
}

func (s *CompanyLeaderboardService) List(
	ctx context.Context,
	limit int,
	offset int,
) (*CompanyLeaderboardResponse, error) {
	return s.ListTeam(ctx, "company", limit, offset)
}

func (s *CompanyLeaderboardService) ListTeam(
	ctx context.Context,
	accountType string,
	limit int,
	offset int,
) (*CompanyLeaderboardResponse, error) {
	if !supportedCleaningLeaderboardType(accountType) {
		return nil, errUnsupportedCleaningLeaderboardType
	}

	if limit <= 0 {
		limit = 50
	}

	if limit > 100 {
		limit = 100
	}

	if offset < 0 {
		offset = 0
	}

	entries, err := s.repo.ListTeamLeaderboard(ctx, accountType)
	if err != nil {
		return nil, err
	}

	for i := range entries {
		scoreCompany(&entries[i])
	}

	if err := s.enrichCompanyCredentials(ctx, entries); err != nil {
		return nil, err
	}

	sort.Slice(entries, func(i, j int) bool {
		return companyLeaderboardLess(
			entries[i],
			entries[j],
			lifetimeLeaderboardReleased,
		)
	})

	for i := range entries {
		entries[i].Rank = i + 1
	}

	total := len(entries)

	start := offset
	if start > total {
		start = total
	}

	end := start + limit
	if end > total {
		end = total
	}

	items := append(
		[]CompanyLeaderboardEntry{},
		entries[start:end]...,
	)

	return &CompanyLeaderboardResponse{
		Items:  items,
		Total:  total,
		Limit:  limit,
		Offset: offset,
	}, nil
}

func (s *CompanyLeaderboardService) enrichCompanyCredentials(
	ctx context.Context,
	entries []CompanyLeaderboardEntry,
) error {
	for i := range entries {
		entries[i].CredentialScoreMax = MaxCredentialScore
	}

	if s.credentials == nil || len(entries) == 0 {
		return nil
	}

	companyIDs := make([]uint, 0, len(entries))
	seen := make(map[uint]bool)

	for _, entry := range entries {
		if entry.CompanyID == 0 || seen[entry.CompanyID] {
			continue
		}

		seen[entry.CompanyID] = true
		companyIDs = append(companyIDs, entry.CompanyID)
	}

	if len(companyIDs) == 0 {
		return nil
	}

	records, err := s.credentials.GetCompanyCredentialsBatch(ctx, companyIDs)
	if err != nil {
		return err
	}

	now := time.Now().UTC()

	for i := range entries {
		entries[i].CredentialScore = calculateCompanyCredentialScore(
			entries[i].CompanyID,
			records[entries[i].CompanyID],
			now,
		)
	}

	return nil
}

func companyLeaderboardLess(
	a CompanyLeaderboardEntry,
	b CompanyLeaderboardEntry,
	lifetime bool,
) bool {
	if lifetime && a.LifetimeXP != b.LifetimeXP {
		return a.LifetimeXP > b.LifetimeXP
	}

	if a.ReputationScore != b.ReputationScore {
		return a.ReputationScore > b.ReputationScore
	}

	if a.ReliabilityScore != b.ReliabilityScore {
		return a.ReliabilityScore > b.ReliabilityScore
	}

	if a.CompletedJobs != b.CompletedJobs {
		return a.CompletedJobs > b.CompletedJobs
	}

	return a.CompanyID < b.CompanyID
}
