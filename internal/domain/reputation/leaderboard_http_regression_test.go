package reputation

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestLeaderboardHTTPRegression(t *testing.T) {
	endpoints := []struct {
		name        string
		path        string
		accountType string
	}{
		{"solo", "/reputation/leaderboard/solo", "solo"},
		{"general", "/reputation/leaderboard", ""},
	}

	for _, endpoint := range endpoints {
		t.Run(endpoint.name, func(t *testing.T) {
			tests := []struct {
				name       string
				query      string
				wantStatus int
				wantCall   bool
				failRepo   bool
			}{
				{
					name:       "success",
					query:      "?limit=5&offset=2&sort_by=rating&sort_order=asc",
					wantStatus: http.StatusOK,
					wantCall:   true,
				},
				{
					name:       "invalid limit",
					query:      "?limit=invalid",
					wantStatus: http.StatusBadRequest,
				},
				{
					name:       "invalid offset",
					query:      "?offset=invalid",
					wantStatus: http.StatusBadRequest,
				},
				{
					name:       "repository failure",
					query:      "?limit=5",
					wantStatus: http.StatusInternalServerError,
					wantCall:   true,
					failRepo:   true,
				},
			}

			for _, tc := range tests {
				t.Run(tc.name, func(t *testing.T) {
					called := false

					repo := &mockRepository{
						listLeaderboardFn: func(
							ctx context.Context,
							filters LeaderboardFilters,
						) ([]LeaderboardEntry, error) {
							called = true

							if filters.AccountType != endpoint.accountType {
								t.Fatalf(
									"expected account type %q, got %q",
									endpoint.accountType,
									filters.AccountType,
								)
							}

							if tc.failRepo {
								return nil, errors.New("repository unavailable")
							}

							return []LeaderboardEntry{}, nil
						},
					}

					router := chi.NewRouter()
					RegisterRoutes(
						router,
						NewHandler(NewService(repo)),
					)

					request := httptest.NewRequest(
						http.MethodGet,
						endpoint.path+tc.query,
						nil,
					)
					recorder := httptest.NewRecorder()

					router.ServeHTTP(recorder, request)

					if recorder.Code != tc.wantStatus {
						t.Fatalf(
							"expected HTTP %d, got %d: %s",
							tc.wantStatus,
							recorder.Code,
							recorder.Body.String(),
						)
					}

					if called != tc.wantCall {
						t.Fatalf(
							"expected repository called=%v, got %v",
							tc.wantCall,
							called,
						)
					}
				})
			}
		})
	}
}
