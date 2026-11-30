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
		ID:       replacementID,
		IsActive: true,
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
				ID:        replacementID,
				CompanyID: &companyID,
				IsActive:  true,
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
	propertyID := uint(20)

	tests := []struct {
		name       string
		propertyID *uint
		changed    bool
		wantArg    interface{}
	}{
		{
			name: "preserve existing property with nil snapshot",
		},
		{
			name:       "preserve existing property with stale snapshot",
			propertyID: &propertyID,
			wantArg:    int64(20),
		},
		{
			name:       "replace property association",
			propertyID: &propertyID,
			changed:    true,
			wantArg:    int64(20),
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

			job := &Job{
				ID:                12,
				PropertyID:        tt.propertyID,
				propertyIDChanged: tt.changed,
				Title:             "Updated job",
				Description:       "Domestic cleaning",
				Location:          "London",
				JobType:           "domestic",
				ListingType:       "shift",
				Budget:            100,
				Status:            "open",
			}

			mock.ExpectExec(
				`(?s)UPDATE jobs.*property_id\s*=\s*CASE\s+WHEN\s+\$12::boolean\s+THEN\s+\$13::bigint\s+ELSE\s+property_id\s+END`,
			).
				WithArgs(
					job.Title,
					job.Description,
					job.Location,
					job.Latitude,
					job.Longitude,
					job.JobType,
					job.ListingType,
					job.Budget,
					job.Status,
					sqlmock.AnyArg(),
					job.ID,
					tt.changed,
					tt.wantArg,
				).
				WillReturnResult(sqlmock.NewResult(0, 1))

			if err := repo.Update(context.Background(), job); err != nil {
				t.Fatalf("unexpected SQL update error: %v", err)
			}

			if job.propertyIDChanged {
				t.Fatal("successful persistence must reset change flag")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Fatalf("unmet SQL expectations: %v", err)
			}
		})
	}
}
