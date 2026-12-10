package jobs

import (
	"context"
	"errors"
	"testing"

	propertyprofiles "github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestServiceCreatePropertyIdempotencyRetry(t *testing.T) {
	propertyID := uint(10)

	tests := []struct {
		name       string
		retryError error
		wantError  error
	}{
		{
			name: "accessible property",
		},
		{
			name:       "revoked property access",
			retryError: propertyprofiles.ErrForbidden,
			wantError:  ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := newIdempotencyTestRepository()
			service := NewService(repo, nil, nil)

			authorizer := &retryPropertyAuthorizer{
				property: &propertyprofiles.Property{
					ID:              propertyID,
					IsActive:        true,
					PropertyPurpose: "personal_cleaning",
					PropertyType:    "house",
				},
			}

			service.SetPropertyAuthorizer(authorizer)

			req := testIdempotencyRequest("property-retry")
			req.JobPurpose = "personal_cleaning"
			req.JobType = "domestic"
			req.ListingType = "shift"
			req.PropertyID = &propertyID

			first, err := service.Create(
				context.Background(),
				5,
				req,
			)
			if err != nil {
				t.Fatalf("initial creation failed: %v", err)
			}

			authorizer.err = tt.retryError
			callsBeforeRetry := authorizer.calls

			second, err := service.Create(
				context.Background(),
				5,
				req,
			)

			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected %v, got %v", tt.wantError, err)
				}

				if second != nil {
					t.Fatal("forbidden retry must not return a job")
				}
			} else {
				if err != nil {
					t.Fatalf("retry failed: %v", err)
				}

				if second == nil || second.ID != first.ID {
					t.Fatal("retry must return original job")
				}
			}

			wantRetryCalls := 2
			if tt.wantError != nil {
				wantRetryCalls = 1
			}
			if authorizer.calls != callsBeforeRetry+wantRetryCalls {
				t.Fatal("retry must recheck property access")
			}

			if repo.creates != 1 {
				t.Fatalf("expected one creation, got %d", repo.creates)
			}
		})
	}
}

func TestServiceCreateTransactionalPropertyIdempotencyRetry(t *testing.T) {
	propertyID := uint(10)
	key := "transaction-property-retry"

	req := testIdempotencyRequest(key)
	req.JobPurpose = "personal_cleaning"
	req.JobType = "domestic"
	req.ListingType = "shift"
	req.PropertyID = &propertyID

	requestHash, err := hashJobRequest(req)
	if err != nil {
		t.Fatal(err)
	}

	tests := []struct {
		name        string
		propertyErr error
		wantErr     error
	}{
		{
			name: "accessible property",
		},
		{
			name:        "revoked property access",
			propertyErr: propertyprofiles.ErrForbidden,
			wantErr:     ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &transactionalIdempotencyTestRepository{
				idempotencyTestRepository: newIdempotencyTestRepository(),
				existingJob: &Job{
					ID:                     101,
					ClientID:               5,
					PropertyID:             &propertyID,
					IdempotencyKey:         &key,
					IdempotencyRequestHash: &requestHash,
				},
			}

			service := NewService(repo, nil, nil)

			authorizer := &retryPropertyAuthorizer{
				property: &propertyprofiles.Property{
					ID:              propertyID,
					IsActive:        true,
					PropertyPurpose: "personal_cleaning",
					PropertyType:    "house",
				},
				err: tt.propertyErr,
			}

			service.SetPropertyAuthorizer(authorizer)

			job, err := service.Create(
				context.Background(),
				5,
				req,
			)

			if tt.wantErr != nil {
				if !errors.Is(err, tt.wantErr) {
					t.Fatalf("expected %v, got %v", tt.wantErr, err)
				}

				if job != nil {
					t.Fatal("forbidden retry must not return a job")
				}
			} else {
				if err != nil {
					t.Fatalf("expected successful retry, got %v", err)
				}

				if job == nil || job.ID != 101 {
					t.Fatal("expected original job")
				}
			}

			if authorizer.calls == 0 {
				t.Fatal("property authorisation was not checked")
			}
		})
	}
}

func TestServiceCreateSameKeyDifferentProperty(t *testing.T) {
	repo := newIdempotencyTestRepository()
	service := NewService(repo, nil, nil)

	firstPropertyID := uint(10)
	secondPropertyID := uint(11)

	service.SetPropertyAuthorizer(&retryPropertyAuthorizer{
		property: &propertyprofiles.Property{
			ID:              firstPropertyID,
			IsActive:        true,
			PropertyPurpose: "personal_cleaning",
			PropertyType:    "house",
		},
	})

	req := testIdempotencyRequest("property-conflict")
	req.JobPurpose = "personal_cleaning"
	req.JobType = "domestic"
	req.ListingType = "shift"
	req.PropertyID = &firstPropertyID

	_, err := service.Create(context.Background(), 5, req)
	if err != nil {
		t.Fatal(err)
	}

	req.PropertyID = &secondPropertyID

	_, err = service.Create(context.Background(), 5, req)

	if !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected ErrIdempotencyConflict, got %v", err)
	}

	if repo.creates != 1 {
		t.Fatalf("expected one creation, got %d", repo.creates)
	}
}
