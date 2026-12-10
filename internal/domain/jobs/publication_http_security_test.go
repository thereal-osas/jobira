package jobs

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestPublicationHTTPUpdateConflict(t *testing.T) {
	for _, conflict := range []error{
		ErrConcurrentJobUpdate,
		fmt.Errorf("update conflict: %w", ErrConcurrentJobUpdate),
	} {
		t.Run(conflict.Error(), func(t *testing.T) {
			calls := 0

			repo := &MockRepository{
				GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
					return &Job{
						ID:         id,
						ClientID:   5,
						Status:     StatusOpen,
						JobPurpose: "personal_cleaning",
						JobType:    "domestic",
					}, nil
				},
				UpdateFunc: func(ctx context.Context, job *Job) error {
					calls++
					return conflict
				},
			}

			handler := NewHandler(NewService(repo, nil, nil))

			req := authenticatedRequestWithURLParam(
				http.MethodPut,
				"/jobs/12",
				`{
                    "title":"Updated title",
                    "description":"Updated description",
                    "location":"London",
                    "job_type":"domestic",
                    "listing_type":"shift",
                    "budget":100
                }`,
				"id", "12",
				identity.UserIdentity{
					UserID: 5,
					Role:   "user",
				},
			)

			rec := httptest.NewRecorder()
			handler.Update(rec, req)

			if rec.Code != http.StatusConflict || calls != 1 {
				t.Fatalf(
					"status=%d calls=%d body=%s",
					rec.Code, calls, rec.Body.String(),
				)
			}
		})
	}
}

func TestPublicationHTTPStatusConflict(t *testing.T) {
	for _, conflict := range []error{
		ErrConcurrentJobUpdate,
		fmt.Errorf("status conflict: %w", ErrConcurrentJobUpdate),
	} {
		t.Run(conflict.Error(), func(t *testing.T) {
			calls := 0

			repo := &MockRepository{
				GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
					return &Job{
						ID:       id,
						ClientID: 5,
						Status:   StatusOpen,
					}, nil
				},
				UpdateFunc: func(ctx context.Context, job *Job) error {
					calls++
					return conflict
				},
			}

			handler := NewHandler(NewService(repo, nil, nil))

			req := authenticatedRequestWithURLParam(
				http.MethodPatch,
				"/jobs/12/status",
				`{"status":"paused"}`,
				"id", "12",
				identity.UserIdentity{
					UserID: 5,
					Role:   "client",
				},
			)

			rec := httptest.NewRecorder()
			handler.ChangeStatus(rec, req)

			if rec.Code != http.StatusConflict || calls != 1 {
				t.Fatalf(
					"status=%d calls=%d body=%s",
					rec.Code, calls, rec.Body.String(),
				)
			}
		})
	}
}

func TestPublicationHTTPUnpaidBypass(t *testing.T) {
	for _, requested := range []string{
		"open", "paused", "closed", "completed",
	} {
		t.Run(requested, func(t *testing.T) {
			calls := 0

			repo := &MockRepository{
				GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
					return &Job{
						ID:       id,
						ClientID: 5,
						Status:   StatusPendingPayment,
					}, nil
				},
				UpdateFunc: func(ctx context.Context, job *Job) error {
					calls++
					return nil
				},
			}

			handler := NewHandler(NewService(repo, nil, nil))

			req := authenticatedRequestWithURLParam(
				http.MethodPatch,
				"/jobs/12/status",
				fmt.Sprintf(`{"status":%q}`, requested),
				"id", "12",
				identity.UserIdentity{
					UserID: 5,
					Role:   "client",
				},
			)

			rec := httptest.NewRecorder()
			handler.ChangeStatus(rec, req)

			if rec.Code != http.StatusConflict || calls != 0 {
				t.Fatalf(
					"status=%d calls=%d body=%s",
					rec.Code, calls, rec.Body.String(),
				)
			}
		})
	}
}

func TestPublicationHTTPLegitimateTransitions(t *testing.T) {
	tests := []struct {
		current   string
		requested string
	}{
		{"open", "paused"},
		{"open", "closed"},
		{"paused", "open"},
		{"paused", "closed"},
	}

	for _, tt := range tests {
		t.Run(tt.current+"_to_"+tt.requested, func(t *testing.T) {
			calls := 0

			repo := &MockRepository{
				GetByIDFunc: func(ctx context.Context, id uint) (*Job, error) {
					return &Job{
						ID:          id,
						ClientID:    5,
						JobPurpose:  "personal_cleaning",
						JobType:     "domestic",
						ListingType: "shift",
						Status:      tt.current,
					}, nil
				},
				UpdateFunc: func(ctx context.Context, job *Job) error {
					calls++

					if job.Status != tt.requested {
						t.Fatalf("unexpected status: %s", job.Status)
					}

					return nil
				},
			}

			handler := NewHandler(NewService(repo, nil, nil))

			req := authenticatedRequestWithURLParam(
				http.MethodPatch,
				"/jobs/12/status",
				fmt.Sprintf(`{"status":%q}`, tt.requested),
				"id", "12",
				identity.UserIdentity{
					UserID: 5,
					Role:   "client",
				},
			)

			rec := httptest.NewRecorder()
			handler.ChangeStatus(rec, req)

			if rec.Code != http.StatusOK || calls != 1 {
				t.Fatalf(
					"status=%d calls=%d body=%s",
					rec.Code, calls, rec.Body.String(),
				)
			}
		})
	}
}
