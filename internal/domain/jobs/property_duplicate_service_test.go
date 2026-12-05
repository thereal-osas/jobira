package jobs

import (
	"context"
	"errors"
	"testing"

	propertyprofiles "github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestServiceDuplicatePropertyAssociation(t *testing.T) {
	propertyID := uint(10)
	companyID := uint(7)
	otherCompanyID := uint(8)

	tests := []struct {
		name          string
		propertyID    *uint
		companyID     *uint
		property      *propertyprofiles.Property
		propertyError error
		noAuthorizer  bool
		wantError     error
	}{
		{
			name:       "active personal property",
			propertyID: &propertyID,
			property: &propertyprofiles.Property{
				ID:              propertyID,
				IsActive:        true,
				PropertyPurpose: "personal_cleaning",
				PropertyType:    "house",
			},
		},
		{
			name: "legacy job without property",
		},
		{
			name:          "revoked property access",
			propertyID:    &propertyID,
			propertyError: propertyprofiles.ErrForbidden,
			wantError:     ErrForbidden,
		},
		{
			name:       "inactive property",
			propertyID: &propertyID,
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: false,
			},
			wantError: ErrForbidden,
		},
		{
			name:       "authorized company property",
			propertyID: &propertyID,
			companyID:  &companyID,
			property: &propertyprofiles.Property{
				ID:              propertyID,
				CompanyID:       &companyID,
				IsActive:        true,
				PropertyPurpose: "personal_cleaning",
				PropertyType:    "house",
			},
		},
		{
			name:       "company property mismatch",
			propertyID: &propertyID,
			companyID:  &companyID,
			property: &propertyprofiles.Property{
				ID:              propertyID,
				CompanyID:       &otherCompanyID,
				IsActive:        true,
				PropertyPurpose: "personal_cleaning",
				PropertyType:    "house",
			},
			wantError: ErrForbidden,
		},
		{
			name:          "property not found",
			propertyID:    &propertyID,
			propertyError: propertyprofiles.ErrPropertyNotFound,
			wantError:     ErrForbidden,
		},
		{
			name:         "missing property authorizer",
			propertyID:   &propertyID,
			noAuthorizer: true,
			wantError:    ErrForbidden,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			original := &Job{
				ID:          12,
				ClientID:    5,
				CompanyID:   tt.companyID,
				PropertyID:  tt.propertyID,
				Title:       "Domestic cleaner needed",
				Description: "Weekly property cleaning",
				Location:    "London",
				JobPurpose:  "personal_cleaning",
				JobType:     "domestic",
				ListingType: "shift",
				Budget:      80,
				Status:      "closed",
			}

			creates := 0

			repo := &MockRepository{
				GetByIDFunc: func(
					ctx context.Context,
					id uint,
				) (*Job, error) {
					if id != original.ID {
						t.Fatalf("unexpected source job ID: %d", id)
					}

					return original, nil
				},
				CreateFunc: func(
					ctx context.Context,
					job *Job,
				) error {
					creates++

					if !sameOptionalUint(job.PropertyID, tt.propertyID) {
						t.Fatal("duplicated job must preserve property ID")
					}

					if !sameOptionalUint(job.CompanyID, tt.companyID) {
						t.Fatal("duplicated job must preserve company ID")
					}

					if job.RepostedFromJobID == nil ||
						*job.RepostedFromJobID != original.ID {
						t.Fatal("duplicated job must preserve source ID")
					}

					job.ID = 99
					return nil
				},
			}

			service := NewService(repo, nil, nil)

			service.CompanyAuthorizer = &MockCompanyAuthorizer{
				CanManageCompanyFunc: func(
					ctx context.Context,
					gotCompanyID uint,
					userID uint,
				) (bool, error) {
					if tt.companyID == nil ||
						gotCompanyID != *tt.companyID ||
						userID != 5 {
						t.Fatal("unexpected company authorization request")
					}

					return true, nil
				},
			}

			authorizer := &retryPropertyAuthorizer{
				property: tt.property,
				err:      tt.propertyError,
			}

			if !tt.noAuthorizer {
				service.SetPropertyAuthorizer(authorizer)
			}

			result, err := service.Duplicate(
				context.Background(),
				original.ID,
				5,
			)

			if tt.propertyID != nil && !tt.noAuthorizer {
				if authorizer.calls == 0 {
					t.Fatal("property access must be checked")
				}
			} else if authorizer.calls != 0 {
				t.Fatal("unexpected property authorization")
			}

			if tt.wantError != nil {
				if !errors.Is(err, tt.wantError) {
					t.Fatalf("expected %v, got %v", tt.wantError, err)
				}

				if result != nil {
					t.Fatal("rejected duplication must not return a job")
				}

				if creates != 0 {
					t.Fatal("rejected duplication must not create a job")
				}

				return
			}

			if err != nil {
				t.Fatalf("duplication failed: %v", err)
			}

			if result == nil || result.ID != 99 {
				t.Fatal("expected duplicated job ID 99")
			}

			if !sameOptionalUint(result.PropertyID, tt.propertyID) {
				t.Fatal("returned job must preserve property ID")
			}

			if !sameOptionalUint(result.CompanyID, tt.companyID) {
				t.Fatal("returned job must preserve company ID")
			}

			if result.RepostedFromJobID == nil ||
				*result.RepostedFromJobID != original.ID {
				t.Fatal("returned job must preserve repost source")
			}

			if creates != 1 {
				t.Fatalf("expected one creation, got %d", creates)
			}

			if original.Status != "closed" {
				t.Fatal("original job status must remain unchanged")
			}
		})
	}
}
