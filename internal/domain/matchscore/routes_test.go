package matchscore

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func matchScoreAuthMiddlewareForTest(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(
		func(
			w http.ResponseWriter,
			r *http.Request,
		) {
			ctx := identity.WithUser(
				r.Context(),
				identity.UserIdentity{
					UserID: 5,
					Role:   "client",
				},
			)

			next.ServeHTTP(
				w,
				r.WithContext(ctx),
			)
		},
	)
}

func TestMatchScoreRoutes_GetJobMatches(
	t *testing.T,
) {
	repo := &mockRepository{
		jobBelongsToClientFn: func(
			context.Context,
			uint,
			uint,
		) (bool, error) {
			return true, nil
		},

		listCandidatesFn: func(
			context.Context,
			uint,
			uint,
		) ([]CandidateData, error) {
			return []CandidateData{
				{
					ApplicationID: 1,
					JobID:         10,
					ClientID:      5,
					CleanerID:     20,
					CleanerName:   "London Cleaner",

					JobType:             "domestic",
					JobLocation:         "Canary Wharf, London",
					CleanerLocation:     "London",
					CleanerPostcodeArea: "E14",
					ServicesOffered:     "domestic",
					AvailabilityStatus:  "available",

					JobLatitude:       candidateRadiusFloat(51.5061),
					JobLongitude:      candidateRadiusFloat(-0.0181),
					CleanerLatitude:   candidateRadiusFloat(51.4826),
					CleanerLongitude:  candidateRadiusFloat(0.0077),
					TravelRadiusMiles: 15,
				},
				{
					ApplicationID: 2,
					JobID:         10,
					ClientID:      5,
					CleanerID:     21,
					CleanerName:   "Manchester Cleaner",

					JobType:             "domestic",
					JobLocation:         "Canary Wharf, London",
					CleanerLocation:     "Manchester",
					CleanerPostcodeArea: "M1",
					ServicesOffered:     "domestic",
					AvailabilityStatus:  "available",

					JobLatitude:       candidateRadiusFloat(51.5061),
					JobLongitude:      candidateRadiusFloat(-0.0181),
					CleanerLatitude:   candidateRadiusFloat(53.4808),
					CleanerLongitude:  candidateRadiusFloat(-2.2426),
					TravelRadiusMiles: 15,
				},
			}, nil
		},
	}

	service := NewService(repo)
	handler := NewHandler(service)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		matchScoreAuthMiddlewareForTest,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/match-score/jobs/10",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(
		recorder,
		req,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var response struct {
		TotalApplicants int `json:"total_applicants"`
		Matches         []struct {
			CleanerID          uint     `json:"cleaner_id"`
			DistanceMiles      *float64 `json:"distance_miles"`
			WithinTravelRadius *bool    `json:"within_travel_radius"`
		} `json:"matches"`
	}

	if err := json.Unmarshal(recorder.Body.Bytes(), &response); err != nil {
		t.Fatalf("invalid API JSON: %v", err)
	}

	if response.TotalApplicants != 2 || len(response.Matches) != 2 {
		t.Fatalf("expected both applicants, got %+v", response)
	}

	for _, match := range response.Matches {
		if match.DistanceMiles == nil || match.WithinTravelRadius == nil {
			t.Fatalf("missing radius information for cleaner %d", match.CleanerID)
		}

		switch match.CleanerID {
		case 20:
			if !*match.WithinTravelRadius {
				t.Fatal("London cleaner should be within radius")
			}
		case 21:
			if *match.WithinTravelRadius {
				t.Fatal("Manchester cleaner should be outside radius")
			}
		default:
			t.Fatalf("unexpected cleaner ID %d", match.CleanerID)
		}
	}
}

func TestMatchScoreRoutes_NotFound(
	t *testing.T,
) {
	repo := &mockRepository{}

	service := NewService(repo)
	handler := NewHandler(service)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		matchScoreAuthMiddlewareForTest,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/match-score/not-a-route",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(
		recorder,
		req,
	)

	if recorder.Code !=
		http.StatusNotFound {
		t.Fatalf(
			"expected status %d, got %d",
			http.StatusNotFound,
			recorder.Code,
		)
	}
}

func TestMatchScoreRoutes_GetMyJobMatches(
	t *testing.T,
) {
	repo := &mockRepository{
		listOpenJobsForCleanerFn: func(
			_ context.Context,
			cleanerID uint,
		) ([]JobCandidateData, error) {
			if cleanerID != 5 {
				t.Fatalf(
					"expected authenticated user ID 5, got %d",
					cleanerID,
				)
			}

			return []JobCandidateData{
				{
					JobID:       101,
					ClientID:    8,
					CleanerID:   cleanerID,
					Title:       "Domestic cleaning job",
					Description: "Weekly domestic clean",
					JobLocation: "London",
					JobType:     "domestic",
					ListingType: "job",
					Budget:      100,

					CleanerLocation:     "London",
					CleanerPostcodeArea: "E14",
					ServicesOffered:     "domestic",
					AvailabilityStatus:  "available",
				},
			}, nil
		},
	}

	service := NewService(
		repo,
	)

	handler := NewHandler(
		service,
	)

	router := chi.NewRouter()

	RegisterRoutes(
		router,
		handler,
		matchScoreAuthMiddlewareForTest,
	)

	req := httptest.NewRequest(
		http.MethodGet,
		"/match-score/jobs/mine",
		nil,
	)

	recorder := httptest.NewRecorder()

	router.ServeHTTP(
		recorder,
		req,
	)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected status %d, got %d: %s",
			http.StatusOK,
			recorder.Code,
			recorder.Body.String(),
		)
	}
}
