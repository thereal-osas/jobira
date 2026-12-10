package applications

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestApplicationRoute_RightToWorkEnforcement(t *testing.T) {
	verificationError := errors.New("verification database unavailable")

	tests := []struct {
		name        string
		enforce     bool
		withChecker bool
		verified    bool
		checkErr    error
		wantStatus  int
		wantCreate  bool
	}{
		{
			name:        "approved cleaner can apply",
			enforce:     true,
			withChecker: true,
			verified:    true,
			wantStatus:  http.StatusCreated,
			wantCreate:  true,
		},
		{
			name:        "missing verification blocks application",
			enforce:     true,
			withChecker: true,
			verified:    false,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:        "expired verification blocks application",
			enforce:     true,
			withChecker: true,
			verified:    false,
			wantStatus:  http.StatusForbidden,
		},
		{
			name:       "missing checker returns unavailable",
			enforce:    true,
			wantStatus: http.StatusServiceUnavailable,
		},
		{
			name:        "verification error returns server unavailable",
			enforce:     true,
			withChecker: true,
			checkErr:    verificationError,
			wantStatus:  http.StatusServiceUnavailable,
		},
		{
			name:        "disabled enforcement allows application",
			enforce:     false,
			withChecker: true,
			verified:    false,
			wantStatus:  http.StatusCreated,
			wantCreate:  true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			created := false

			repo := &MockRepository{
				GetJobClientIDFunc: func(
					ctx context.Context,
					jobID uint,
				) (uint, error) {
					return 99, nil
				},
				GetJobStatusFunc: func(
					ctx context.Context,
					jobID uint,
				) (string, error) {
					return "open", nil
				},
				CreateFunc: func(
					ctx context.Context,
					application *Application,
				) error {
					created = true
					application.ID = 123
					return nil
				},
			}

			service := NewService(
				repo,
				nil,
				nil,
				nil,
				nil,
				nil,
			)

			var checker VerificationChecker

			if tt.withChecker {
				checker = &mockRightToWorkChecker{
					verified: tt.verified,
					err:      tt.checkErr,
				}
			}

			service.ConfigureRightToWork(checker, tt.enforce)

			router := chi.NewRouter()

			authMiddleware := func(next http.Handler) http.Handler {
				return next
			}

			RegisterRoutes(
				router,
				NewHandler(service),
				authMiddleware,
			)

			request := newAuthenticatedRequest(
				http.MethodPost,
				"/applications/jobs/10",
				CreateApplicationRequest{
					CoverMessage: "Available for this cleaning job",
					ProposedRate: 75,
				},
				20,
				"cleaner",
			)

			recorder := httptest.NewRecorder()
			router.ServeHTTP(recorder, request)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if created != tt.wantCreate {
				t.Fatalf(
					"expected application created=%v, got %v",
					tt.wantCreate,
					created,
				)
			}
		})
	}
}
