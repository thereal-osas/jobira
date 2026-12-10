package reputation

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestDuoLeaderboardHTTP(t *testing.T) {
	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:     10,
				CompanyName:   "Duo Alpha",
				CompletedJobs: 30,
				TotalReviews:  20,
				AverageRating: 4.9,
				RepeatClients: 8,
			},
			{
				CompanyID:     20,
				CompanyName:   "Duo Beta",
				CompletedJobs: 2,
				TotalReviews:  2,
				AverageRating: 5,
			},
		},
	}

	router := chi.NewRouter()
	service := NewCompanyLeaderboardService(repo)

	registerTeamLeaderboardRoutes(router, service)

	t.Run("returns ranked Duo accounts", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/reputation/leaderboard/duo?limit=1&offset=0",
			nil,
		)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf(
				"expected 200, got %d: %s",
				rec.Code,
				rec.Body.String(),
			)
		}

		if repo.requestedType != "duo" {
			t.Fatalf(
				"expected duo account type, got %q",
				repo.requestedType,
			)
		}

		var result CompanyLeaderboardResponse
		if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}

		if result.Total != 2 || len(result.Items) != 1 {
			t.Fatalf("unexpected pagination: %+v", result)
		}

		if result.Items[0].CompanyID != 10 {
			t.Fatalf("unexpected first Duo: %+v", result.Items[0])
		}

		if result.Items[0].Rank != 1 {
			t.Fatalf("expected rank 1, got %d", result.Items[0].Rank)
		}

		if result.Items[0].ReputationScore < 0 ||
			result.Items[0].ReputationScore > 100 {
			t.Fatalf("invalid reputation score")
		}
	})

	t.Run("rejects invalid limit", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/reputation/leaderboard/duo?limit=invalid",
			nil,
		)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})

	t.Run("rejects negative offset", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/reputation/leaderboard/duo?offset=-1",
			nil,
		)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected 400, got %d", rec.Code)
		}
	})
}

func TestSmallTeamLeaderboardHTTP(t *testing.T) {
	repo := &mockCompanyLeaderboardRepository{
		entries: []CompanyLeaderboardEntry{
			{
				CompanyID:     30,
				CompanyName:   "Established Small Team",
				CompletedJobs: 30,
				TotalReviews:  25,
				AverageRating: 4.9,
				RepeatClients: 10,
			},
			{
				CompanyID:     40,
				CompanyName:   "New Small Team",
				CompletedJobs: 2,
				TotalReviews:  2,
				AverageRating: 5,
			},
		},
	}

	router := chi.NewRouter()
	service := NewCompanyLeaderboardService(repo)
	registerTeamLeaderboardRoutes(router, service)

	t.Run("returns ranked Small Team accounts", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/reputation/leaderboard/small-teams?limit=1&offset=0",
			nil,
		)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("expected HTTP 200, got %d: %s",
				rec.Code, rec.Body.String())
		}

		if repo.requestedType != "small_team" {
			t.Fatalf("expected small_team, got %q", repo.requestedType)
		}

		var result CompanyLeaderboardResponse
		if err := json.NewDecoder(rec.Body).Decode(&result); err != nil {
			t.Fatal(err)
		}

		if result.Total != 2 || len(result.Items) != 1 {
			t.Fatalf("unexpected pagination: %+v", result)
		}

		if result.Items[0].CompanyID != 30 {
			t.Fatalf("unexpected first Small Team: %+v", result.Items[0])
		}

		if result.Items[0].Rank != 1 {
			t.Fatalf("expected rank 1, got %d", result.Items[0].Rank)
		}

		if result.Items[0].ReputationScore < 0 ||
			result.Items[0].ReputationScore > 100 {
			t.Fatalf("invalid reputation score: %d",
				result.Items[0].ReputationScore)
		}
	})

	t.Run("rejects invalid limit", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/reputation/leaderboard/small-teams?limit=invalid",
			nil,
		)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected HTTP 400, got %d", rec.Code)
		}
	})

	t.Run("rejects negative offset", func(t *testing.T) {
		req := httptest.NewRequest(
			http.MethodGet,
			"/reputation/leaderboard/small-teams?offset=-1",
			nil,
		)
		rec := httptest.NewRecorder()

		router.ServeHTTP(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("expected HTTP 400, got %d", rec.Code)
		}
	})
}
