package bookings

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func TestHandler_Create_PropertyAuthorization(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)
	otherCompanyID := uint(99)

	tests := []struct {
		name         string
		property     *propertyprofiles.Property
		propertyErr  error
		jobCompany   *uint
		noAuthorizer bool
		wrongOwner   bool
		wantStatus   int
		wantLookups  int
	}{
		{
			name: "authorized_personal_property",
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: true,
			},
			wantStatus:  http.StatusCreated,
			wantLookups: 1,
		},
		{
			name:       "authorized_company_property",
			jobCompany: &companyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &companyID,
				IsActive:  true,
			},
			wantStatus:  http.StatusCreated,
			wantLookups: 1,
		},
		{
			name:        "unauthorized_property",
			propertyErr: propertyprofiles.ErrForbidden,
			wantStatus:  http.StatusForbidden,
			wantLookups: 1,
		},
		{
			name: "inactive_property",
			property: &propertyprofiles.Property{
				ID:       propertyID,
				IsActive: false,
			},
			wantStatus:  http.StatusForbidden,
			wantLookups: 1,
		},
		{
			name:        "missing_property",
			propertyErr: propertyprofiles.ErrPropertyNotFound,
			wantStatus:  http.StatusForbidden,
			wantLookups: 1,
		},
		{
			name:       "cross_company_property",
			jobCompany: &companyID,
			property: &propertyprofiles.Property{
				ID:        propertyID,
				CompanyID: &otherCompanyID,
				IsActive:  true,
			},
			wantStatus:  http.StatusForbidden,
			wantLookups: 1,
		},
		{
			name:         "missing_authorizer",
			noAuthorizer: true,
			wantStatus:   http.StatusForbidden,
		},
		{
			name:       "wrong_job_owner",
			wrongOwner: true,
			wantStatus: http.StatusForbidden,
		},
		{
			name:        "invalid_property_input",
			propertyErr: propertyprofiles.ErrInvalidInput,
			wantStatus:  http.StatusBadRequest,
			wantLookups: 1,
		},
		{
			name:        "property_database_failure",
			propertyErr: errors.New("property database unavailable"),
			wantStatus:  http.StatusInternalServerError,
			wantLookups: 1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writes := 0
			jobReads := 0

			repo := &mockRepository{
				createFn: func(
					ctx context.Context,
					booking *Booking,
				) error {
					writes++

					if booking.PropertyID == nil ||
						*booking.PropertyID != propertyID {
						t.Fatal("incorrect inherited property")
					}

					if !equalBookingAttributionID(
						booking.HiringCompanyID,
						tt.jobCompany,
					) {
						t.Fatal("incorrect company attribution")
					}

					booking.ID = 100
					return nil
				},
			}

			jobRepo := &attributionJobRepository{
				getByIDFn: func(
					ctx context.Context,
					id uint,
				) (*jobs.Job, error) {
					jobReads++

					if id != 10 {
						t.Fatalf("unexpected job ID: %d", id)
					}

					ownerID := uint(5)

					if tt.wrongOwner {
						ownerID = 99
					}

					return &jobs.Job{
						ID:         10,
						ClientID:   ownerID,
						CompanyID:  tt.jobCompany,
						PropertyID: &propertyID,
					}, nil
				},
			}

			service := NewService(
				repo, nil, nil, nil, nil, nil, nil,
			)

			service.SetCompanyAttribution(
				NewCompanyAttributionAdapter(
					jobRepo,
					&attributionCompanyRepository{},
				),
			)

			authorizer := &bookingPropertyAuthorizerMock{
				property: tt.property,
				err:      tt.propertyErr,
			}

			if !tt.noAuthorizer {
				service.SetBookingPropertyAuthorizer(authorizer)
			}

			service.SetHiringCompanyAuthorizer(
				&recurringHiringCompanyAuthorizerMock{
					authorizeFn: func(
						ctx context.Context,
						id uint,
						userID uint,
					) (bool, error) {
						if tt.jobCompany == nil {
							t.Fatal("unexpected company authorization")
						}

						if id != *tt.jobCompany || userID != 5 {
							t.Fatal("incorrect company authorization arguments")
						}

						return true, nil
					},
				},
			)

			handler := NewHandler(service)

			req := httptest.NewRequest(
				http.MethodPost,
				"/bookings",
				strings.NewReader(
					`{"job_id":10,"cleaner_id":30}`,
				),
			)

			req = requestWithUser(req, 5, "client")
			recorder := httptest.NewRecorder()

			handler.Create(recorder, req)

			if recorder.Code != tt.wantStatus {
				t.Fatalf(
					"expected HTTP %d, got %d: %s",
					tt.wantStatus,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			wantWrites := 0

			if tt.wantStatus == http.StatusCreated {
				wantWrites = 1
			}

			if writes != wantWrites {
				t.Fatalf(
					"expected %d booking writes, got %d",
					wantWrites,
					writes,
				)
			}

			if jobReads != 1 {
				t.Fatalf(
					"expected one job read, got %d",
					jobReads,
				)
			}

			if authorizer.calls != tt.wantLookups {
				t.Fatalf(
					"expected %d property lookups, got %d",
					tt.wantLookups,
					authorizer.calls,
				)
			}

			if tt.wantLookups > 0 {
				if authorizer.userID != 5 ||
					authorizer.propertyID != propertyID {
					t.Fatal("incorrect authorization arguments")
				}
			}
		})
	}
}
