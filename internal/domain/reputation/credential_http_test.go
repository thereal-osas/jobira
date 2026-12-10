package reputation

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestCredentialFieldsInReputationHTTPResponse(t *testing.T) {
	repo := &mockRepository{
		refreshFn: func(context.Context, uint) error {
			return nil
		},
		getByCleanerIDFn: func(_ context.Context, id uint) (*CleanerReputation, error) {
			return &CleanerReputation{CleanerID: id}, nil
		},
	}

	credentials := &mockCredentialRepository{
		singleFn: func(context.Context, uint) ([]CredentialEvidence, error) {
			return []CredentialEvidence{
				{VerificationType: "utr_check", Status: "approved"},
				{VerificationType: "insurance", Status: "approved"},
			}, nil
		},
	}

	router := chi.NewRouter()
	RegisterRoutes(router, NewHandler(NewService(repo).WithCredentialRepository(credentials)))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/reputation/10", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected HTTP status %d: %s", recorder.Code, recorder.Body.String())
	}

	var body map[string]any
	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if body["credential_score"] != float64(10) {
		t.Fatalf("expected credential_score=10, got %v", body["credential_score"])
	}
	if body["credential_score_max"] != float64(20) {
		t.Fatalf("expected credential_score_max=20, got %v", body["credential_score_max"])
	}
	if _, exists := body["reputation_score"]; !exists {
		t.Fatal("reputation_score missing from response")
	}
}

func TestCredentialFieldsInLeaderboardHTTPResponse(t *testing.T) {
	repo := &mockRepository{
		listLeaderboardFn: func(context.Context, LeaderboardFilters) ([]LeaderboardEntry, error) {
			return []LeaderboardEntry{{CleanerID: 10}}, nil
		},
	}

	credentials := &mockCredentialRepository{
		batchFn: func(context.Context, []uint) (map[uint][]CredentialEvidence, error) {
			return map[uint][]CredentialEvidence{
				10: {{VerificationType: "insurance", Status: "approved"}},
			}, nil
		},
	}

	router := chi.NewRouter()
	RegisterRoutes(router, NewHandler(NewService(repo).WithCredentialRepository(credentials)))

	recorder := httptest.NewRecorder()
	router.ServeHTTP(recorder, httptest.NewRequest(http.MethodGet, "/reputation/leaderboard", nil))

	if recorder.Code != http.StatusOK {
		t.Fatalf("unexpected HTTP status %d: %s", recorder.Code, recorder.Body.String())
	}

	var body struct {
		Items []map[string]any `json:"items"`
	}

	if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}

	if len(body.Items) != 1 {
		t.Fatalf("expected one leaderboard entry, got %d", len(body.Items))
	}

	item := body.Items[0]
	if item["credential_score"] != float64(5) {
		t.Fatalf("expected credential_score=5, got %v", item["credential_score"])
	}
	if item["credential_score_max"] != float64(20) {
		t.Fatalf("expected credential_score_max=20, got %v", item["credential_score_max"])
	}
	if _, exists := item["reputation_score"]; !exists {
		t.Fatal("reputation_score missing from leaderboard entry")
	}
}
