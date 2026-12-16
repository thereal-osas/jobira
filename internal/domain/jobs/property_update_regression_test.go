package jobs

import (
	"context"
	"errors"
	"testing"

	"github.com/DATA-DOG/go-sqlmock"
	propertyprofiles "github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestServiceUpdatePropertyAssociation(t *testing.T) {
	originalID := uint(10)
	replacementID := uint(20)
	zeroID := uint(0)
	companyID := uint(7)

	activeProperty := &propertyprofiles.Property{
		ID:              replacementID,
		IsActive:        true,
		PropertyPurpose: "personal_cleaning",
		PropertyType:    "house",
	}

	tests := []struct {
		name         string
		request      OptionalPropertyID
		property     *propertyprofiles.Property
		propertyErr  error
		noAuthorizer bool
		wantID       *uint
		wantChanged  bool
		wantError    error
	}{
		{
			name:   "omitted property retains association",
			wantID: &originalID,
		},
		{
			name: "authorized property replacement",
			request: OptionalPropertyID{
				Present: true,
				Value:   &replacementID,
			},
			property:    activeProperty,
			wantID:      &replacementID,
			wantChanged: true,
		},
		{
			name: "explicit null removes association",
			request: OptionalPropertyID{
				Present: true,
			},
			wantChanged: true,
		},
		{
			name: "zero property ID rejected",
			request: OptionalPropertyID{
				Present: true,
				Value:   &zeroID,
			},
			wantError: ErrInvalidInput,
		},
		{
			name: "unauthorized property rejected",
			request: OptionalPropertyID{
				Present: true,
				Value:   &replacementID,
			},
			propertyErr: propertyprofiles.ErrForbidden,
			wantError:   ErrForbidden,
		},
		{
			name: "inactive property rejected",
			request: OptionalPropertyID{
				Present: true,
				Value:   &replacementID,
			},
			property: &propertyprofiles.Property{
				ID:       replacementID,
				IsActive: false,
			},
			wantError: ErrForbidden,
		},
		{
			name: "missing property rejected",
			request: OptionalPropertyID{
				Present: true,
				Value:   &replacementID,
			},
			propertyErr: propertyprofiles.ErrPropertyNotFound,
			wantError:   ErrForbidden,
		},
		{
			name: "company property mismatch rejected",
			request: OptionalPropertyID{
				Present: true,
				Value:   &replacementID,
			},
			property: &propertyprofiles.Property{
				ID:              replacementID,
				CompanyID:       &companyID,
				IsActive:        true,
				PropertyPurpose: "personal_cleaning",
				PropertyType:    "house",
			},
			wantError: ErrForbidden,
		},
		{
			name: "missing authorizer rejected",
			request: OptionalPropertyID{
				Present: true,
				Value:   &replacementID,
			},
			noAuthorizer: true,
			wantError:    ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := &Job{
				ID:          12,
				ClientID:    5,
				PropertyID:  &originalID,
				Title:       "Original job",
				Description: "Domestic cleaning",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
				ListingType: "shift",
				Budget:      80,
				Status:      "open",
			}

			updates := 0

			repo := &MockRepository{
				GetByIDFunc: func(
					ctx context.Context,
					id uint,
				) (*Job, error) {
					return original, nil
				},
				UpdateFunc: func(
					ctx context.Context,
					job *Job,
				) error {
					updates++

					if !sameOptionalUint(job.PropertyID, tt.wantID) {
						t.Fatal("unexpected persisted property ID")
					}

					if job.propertyIDChanged != tt.wantChanged {
						t.Fatal("unexpected property change flag")
					}

					return nil
				},
			}

			service := NewService(repo, nil, nil)

			authorizer := &retryPropertyAuthorizer{
				property: tt.property,
				err:      tt.propertyErr,
			}

			if !tt.request.Present {
				authorizer.property = &propertyprofiles.Property{
					ID:              originalID,
					IsActive:        true,
					PropertyPurpose: "personal_cleaning",
					PropertyType:    "house",
				}
			}
			if !tt.noAuthorizer {
				service.SetPropertyAuthorizer(authorizer)
			}

			req := UpdateJobRequest{
				PropertyID:  tt.request,
				Title:       "Updated job",
				Description: "Domestic cleaning",
				Location:    "London",
				JobType:     "domestic",
				ListingType: "shift",
				Budget:      100,
			}

			result, err := service.Update(
				context.Background(),
				original.ID,
				original.ClientID,
				"client",
				req,
			)

			wantCalls := 0

			if tt.request.Present &&
				tt.request.Value != nil &&
				*tt.request.Value != 0 &&
				!tt.noAuthorizer {
				wantCalls = 1
			}

			if !tt.request.Present {
				wantCalls = 2
			} else if tt.wantError == nil && tt.request.Value != nil {
				wantCalls = 3
			}
			if authorizer.calls != wantCalls {
				t.Fatalf(
					"expected %d authorization calls, got %d",
					wantCalls,
					authorizer.calls,
				)
			}

			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected %v, got %v", tt.wantError, err)
				}

				if updates != 0 {
					t.Fatal("rejected update must not reach persistence")
				}

				if result != nil {
					t.Fatal("rejected update must not return a job")
				}

				if !sameOptionalUint(original.PropertyID, &originalID) {
					t.Fatal("rejected update changed original property")
				}

				if original.propertyIDChanged {
					t.Fatal("rejected update set property change flag")
				}

				return
			}

			if err != nil {
				t.Fatalf("unexpected update error: %v", err)
			}

			if updates != 1 {
				t.Fatalf("expected one update, got %d", updates)
			}

			if result == nil ||
				!sameOptionalUint(result.PropertyID, tt.wantID) {
				t.Fatal("unexpected returned property association")
			}
		})
	}
}

func TestSQLRepository_Update_PropertyAssociation(t *testing.T) {
	existingID := uint(10)
	replacementID := uint(20)

	tests := []struct {
		name     string
		snapshot *uint
		changed  bool
		expected *uint
	}{
		{
			name:     "preserve existing property with nil snapshot",
			expected: &existingID,
		},
		{
			name:     "preserve existing property with stale snapshot",
			snapshot: &replacementID,
			expected: &existingID,
		},
		{
			name:     "replace property association",
			snapshot: &replacementID,
			changed:  true,
			expected: &replacementID,
		},
		{
			name:    "remove property association",
			changed: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			db, mock := newJobsSQLMock(t)
			repo := NewSQLRepository(db)

			persisted := legacyMutationJob(12)
			persisted.PropertyID = &existingID

			job := *persisted
			job.PropertyID = tt.snapshot
			job.propertyIDChanged = tt.changed

			candidate := job
			candidate.PropertyID = tt.expected

			expectLegacyUpdateTransaction(
				mock, persisted, &candidate,
			)

			mock.ExpectExec(
				`(?s)UPDATE jobs.*property_id\s*=\s*CASE\s+WHEN\s+\$12::boolean\s+THEN\s+\$13::bigint\s+ELSE\s+property_id\s+END.*AND status = \$14.*AND updated_at = \$15`,
			).WithArgs(
				candidate.Title,
				candidate.Description,
				candidate.Location,
				candidate.Latitude,
				candidate.Longitude,
				candidate.JobType,
				candidate.ListingType,
				candidate.Budget,
				candidate.Status,
				sqlmock.AnyArg(),
				candidate.ID,
				tt.changed,
				tt.expected,
				StatusOpen,
				persisted.UpdatedAt,
				candidate.JobPurpose,
				false,
			).WillReturnResult(sqlmock.NewResult(0, 1))

			mock.ExpectCommit()

			err := repo.Update(legacyMutationContext(), &job)
			if err != nil {
				t.Fatalf("unexpected SQL update error: %v", err)
			}

			if !sameOptionalUint(job.PropertyID, tt.expected) {
				t.Fatal("incorrect resulting property association")
			}

			if job.propertyIDChanged {
				t.Fatal("successful persistence must reset change flag")
			}

			if !job.UpdatedAt.After(persisted.UpdatedAt) {
				t.Fatal("successful update must advance version")
			}

			assertLegacyMutationExpectations(t, mock)
		})
	}
}
