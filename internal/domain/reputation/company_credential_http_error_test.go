package reputation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestTeamLeaderboardCredentialDatabaseFailureHTTP(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		accountType string
	}{
		{"company", "/reputation/leaderboard/companies", "company"},
		{"duo", "/reputation/leaderboard/duo", "duo"},
		{"small team", "/reputation/leaderboard/small-teams", "small_team"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			repo := &mockCompanyLeaderboardRepository{
				entries: []CompanyLeaderboardEntry{
					{
						CompanyID:     42,
						CompletedJobs: 10,
						TotalReviews:  5,
						AverageRating: 4.8,
					},
				},
			}

			calls := 0

			credentials := &mockCompanyCredentialRepository{
				batchFn: func(
					_ context.Context,
					ids []uint,
				) (map[uint][]CredentialEvidence, error) {
					calls++

					if len(ids) != 1 || ids[0] != 42 {
						t.Fatalf("unexpected company IDs: %v", ids)
					}

					return nil, errors.New("private database failure detail")
				},
			}

			service := NewCompanyLeaderboardService(repo).
				WithCredentialRepository(credentials)

			router := chi.NewRouter()
			registerTeamLeaderboardRoutes(router, service)

			req := httptest.NewRequest(http.MethodGet, tc.path, nil)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if repo.requestedType != tc.accountType {
				t.Fatalf(
					"expected account type %q, got %q",
					tc.accountType,
					repo.requestedType,
				)
			}

			if calls != 1 {
				t.Fatalf("expected one credential query, got %d", calls)
			}

			if rec.Code != http.StatusInternalServerError {
				t.Fatalf(
					"expected HTTP 500, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}

			if !strings.Contains(rec.Body.String(), "internal server error") {
				t.Fatalf("unexpected error response: %s", rec.Body.String())
			}

			if strings.Contains(rec.Body.String(), "private database failure detail") {
				t.Fatal("internal database error leaked to client")
			}
		})
	}
}
