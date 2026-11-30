package bookings

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

type bookingPropertyAuthorizerMock struct {
	property   *propertyprofiles.Property
	err        error
	calls      int
	userID     uint
	propertyID uint
}

func (m *bookingPropertyAuthorizerMock) GetByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*propertyprofiles.Property, error) {
	m.calls++
	m.userID = requesterID
	m.propertyID = propertyID

	return m.property, m.err
}

func TestBookingPropertyAttribution(t *testing.T) {
	propertyID := uint(10)
	companyID := uint(25)
	otherCompanyID := uint(99)
	zeroID := uint(0)

	databaseErr := errors.New("database unavailable")

	tests := []struct {
		name         string
		jobCompany   *uint
		jobProperty  *uint
		property     *propertyprofiles.Property
		propertyErr  error
		jobErr       error
		missingJob   bool
		wrongOwner   bool
		noAuthorizer bool
		wantErr      error
		wantCalls    int
	}{
		{
			name: "legacy personal job",
		},
		{
			name:       "legacy company job",
			jobCompany: &companyID,
		},
		{
			name:        "active personal property",
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: true,
			},
			wantCalls: 1,
		},
		{
			name:        "active company property",
			jobCompany:  &companyID,
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &companyID,
				IsActive:  true,
			},
			wantCalls: 1,
		},
		{
			name:        "wrong job owner",
			jobProperty: &propertyID,
			wrongOwner:  true,
			wantErr:     ErrForbidden,
		},
		{
			name:        "inactive property",
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: false,
			},
			wantErr:   ErrForbidden,
			wantCalls: 1,
		},
		{
			name:        "revoked property access",
			jobProperty: &propertyID,
			propertyErr: propertyprofiles.ErrForbidden,
			wantErr:     ErrForbidden,
			wantCalls:   1,
		},
		{
			name:        "missing property",
			jobProperty: &propertyID,
			propertyErr: propertyprofiles.ErrPropertyNotFound,
			wantErr:     ErrForbidden,
			wantCalls:   1,
		},
		{
			name:        "inactive property error",
			jobProperty: &propertyID,
			propertyErr: propertyprofiles.ErrPropertyInactive,
			wantErr:     ErrForbidden,
			wantCalls:   1,
		},
		{
			name:        "cross company property",
			jobCompany:  &companyID,
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &otherCompanyID,
				IsActive:  true,
			},
			wantErr:   ErrForbidden,
			wantCalls: 1,
		},
		{
			name:        "personal job with company property",
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &companyID,
				IsActive:  true,
			},
			wantErr:   ErrForbidden,
			wantCalls: 1,
		},
		{
			name:        "company job with personal property",
			jobCompany:  &companyID,
			jobProperty: &propertyID,
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: true,
			},
			wantErr:   ErrForbidden,
			wantCalls: 1,
		},
		{
			name:         "missing authorizer",
			jobProperty:  &propertyID,
			noAuthorizer: true,
			wantErr:      ErrForbidden,
		},
		{
			name:        "zero property ID",
			jobProperty: &zeroID,
			wantErr:     ErrInvalidInput,
		},
		{
			name:       "zero company ID",
			jobCompany: &zeroID,
			wantErr:    ErrInvalidInput,
		},
		{
			name:        "property database failure",
			jobProperty: &propertyID,
			propertyErr: databaseErr,
			wantErr:     databaseErr,
			wantCalls:   1,
		},
		{
			name:    "job database failure",
			jobErr:  databaseErr,
			wantErr: databaseErr,
		},
		{
			name:       "missing source job",
			missingJob: true,
			wantErr:    ErrInvalidInput,
		},
		{
			name:        "nil property result",
			jobProperty: &propertyID,
			wantErr:     ErrForbidden,
			wantCalls:   1,
		},
		{
			name:        "invalid property input",
			jobProperty: &propertyID,
			propertyErr: propertyprofiles.ErrInvalidInput,
			wantErr:     ErrInvalidInput,
			wantCalls:   1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			jobReads := 0

			repo := &attributionJobRepository{
				getByIDFn: func(
					ctx context.Context,
					id uint,
				) (*jobs.Job, error) {
					jobReads++

					if id != 12 {
						t.Fatalf("unexpected job ID: %d", id)
					}

					if tt.jobErr != nil {
						return nil, tt.jobErr
					}

					if tt.missingJob {
						return nil, nil
					}

					ownerID := uint(5)

					if tt.wrongOwner {
						ownerID = 99
					}

					return &jobs.Job{
						ID:         12,
						ClientID:   ownerID,
						CompanyID:  tt.jobCompany,
						PropertyID: tt.jobProperty,
					}, nil
				},
			}

			adapter := NewCompanyAttributionAdapter(
				repo,
				&attributionCompanyRepository{},
			)

			mock := &bookingPropertyAuthorizerMock{
				property: tt.property,
				err:      tt.propertyErr,
			}

			var authorizer BookingPropertyAuthorizer = mock

			if tt.noAuthorizer {
				authorizer = nil
			}

			result, err := adapter.GetJobAttribution(
				context.Background(),
				12,
				5,
				authorizer,
			)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf(
					"expected error %v, got %v",
					tt.wantErr,
					err,
				)
			}

			if jobReads != 1 {
				t.Fatalf(
					"expected one job lookup, got %d",
					jobReads,
				)
			}

			if mock.calls != tt.wantCalls {
				t.Fatalf(
					"expected %d property lookups, got %d",
					tt.wantCalls,
					mock.calls,
				)
			}

			if mock.calls > 0 {
				if mock.userID != 5 ||
					tt.jobProperty == nil ||
					mock.propertyID != *tt.jobProperty {
					t.Fatal("incorrect property authorisation arguments")
				}
			}

			if tt.wantErr != nil {
				if result != nil {
					t.Fatal("rejected attribution must return nil")
				}

				return
			}

			if result == nil {
				t.Fatal("expected attribution result")
			}

			if !equalBookingAttributionID(
				result.HiringCompanyID,
				tt.jobCompany,
			) {
				t.Fatal("incorrect hiring company attribution")
			}

			if !equalBookingAttributionID(
				result.PropertyID,
				tt.jobProperty,
			) {
				t.Fatal("incorrect property attribution")
			}

			if result.PropertyID != nil &&
				result.PropertyID == tt.jobProperty {
				t.Fatal("property ID must be independently copied")
			}

			if result.HiringCompanyID != nil &&
				result.HiringCompanyID == tt.jobCompany {
				t.Fatal("company ID must be independently copied")
			}
		})
	}
}

func equalBookingAttributionID(a, b *uint) bool {
	if a == nil || b == nil {
		return a == nil && b == nil
	}

	return *a == *b
}
