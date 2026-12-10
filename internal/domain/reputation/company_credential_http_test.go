package reputation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestTeamLeaderboardCredentialHTTP(t *testing.T) {
	tests := []struct {
		name        string
		path        string
		accountType string
	}{
		{
			name:        "Cleaning Company",
			path:        "/reputation/leaderboard/companies",
			accountType: "company",
		},
		{
			name:        "Duo",
			path:        "/reputation/leaderboard/duo",
			accountType: "duo",
		},
		{
			name:        "Small Team",
			path:        "/reputation/leaderboard/small-teams",
			accountType: "small_team",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			companyID := uint(42)

			repo := &mockCompanyLeaderboardRepository{
				entries: []CompanyLeaderboardEntry{
					{
						CompanyID:     companyID,
						CompanyName:   "Verified Cleaning Team",
						CompletedJobs: 20,
						TotalReviews:  15,
						AverageRating: 4.8,
						RepeatClients: 6,
					},
				},
			}

			credentials := &mockCompanyCredentialRepository{
				batchFn: func(
					_ context.Context,
					ids []uint,
				) (map[uint][]CredentialEvidence, error) {
					if len(ids) != 1 || ids[0] != companyID {
						t.Fatalf("unexpected company IDs: %v", ids)
					}

					return map[uint][]CredentialEvidence{
						companyID: {
							{
								CompanyID:        &companyID,
								VerificationType: "business_registration",
								Status:           "approved",
							},
							{
								CompanyID:        &companyID,
								VerificationType: "insurance",
								Status:           "approved",
							},
						},
					}, nil
				},
			}

			service := NewCompanyLeaderboardService(repo).
				WithCredentialRepository(credentials)

			router := chi.NewRouter()
			registerTeamLeaderboardRoutes(router, service)

			req := httptest.NewRequest(
				http.MethodGet,
				tc.path,
				nil,
			)
			rec := httptest.NewRecorder()

			router.ServeHTTP(rec, req)

			if rec.Code != http.StatusOK {
				t.Fatalf(
					"expected HTTP 200, got %d: %s",
					rec.Code,
					rec.Body.String(),
				)
			}

			if repo.requestedType != tc.accountType {
				t.Fatalf(
					"expected account type %q, got %q",
					tc.accountType,
					repo.requestedType,
				)
			}

			var payload struct {
				Items []struct {
					CompanyID          uint `json:"company_id"`
					Rank               int  `json:"rank"`
					ReputationScore    int  `json:"reputation_score"`
					CredentialScore    int  `json:"credential_score"`
					CredentialScoreMax int  `json:"credential_score_max"`
				} `json:"items"`
			}

			if err := json.NewDecoder(rec.Body).Decode(&payload); err != nil {
				t.Fatal(err)
			}

			if len(payload.Items) != 1 {
				t.Fatalf("expected one entry, got %d", len(payload.Items))
			}

			item := payload.Items[0]

			if item.CompanyID != companyID || item.Rank != 1 {
				t.Fatalf("unexpected leaderboard entry: %+v", item)
			}

			if item.CredentialScore != 12 {
				t.Fatalf(
					"expected 12 credential points, got %d",
					item.CredentialScore,
				)
			}

			if item.CredentialScoreMax != 20 {
				t.Fatalf(
					"expected credential maximum 20, got %d",
					item.CredentialScoreMax,
				)
			}

			if item.ReputationScore < 0 || item.ReputationScore > 100 {
				t.Fatalf(
					"invalid reputation score: %d",
					item.ReputationScore,
				)
			}
		})
	}
}
