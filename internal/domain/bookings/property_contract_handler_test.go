package bookings

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/domain/jobs"
	"github.com/rodrigueghenda/jobira/internal/domain/propertyprofiles"
)

func assertBookingPropertyJSON(
	t *testing.T,
	body map[string]json.RawMessage,
	expected *uint,
) {
	t.Helper()

	raw, exists := body["property_id"]

	if expected == nil {
		if exists {
			t.Fatalf(
				"legacy booking must omit property_id, got %s",
				raw,
			)
		}
		return
	}

	if !exists {
		t.Fatal("property_id missing from booking response")
	}

	var actual uint

	if err := json.Unmarshal(raw, &actual); err != nil {
		t.Fatalf("decode property_id: %v", err)
	}

	if actual != *expected {
		t.Fatalf(
			"expected property_id %d, got %d",
			*expected,
			actual,
		)
	}
}

func TestHandler_Create_PropertyContract(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
		payload    string
	}{
		{
			name:       "personal_property",
			propertyID: &propertyID,
			payload:    `{"job_id":10,"cleaner_id":30}`,
		},
		{
			name:       "company_property",
			propertyID: &propertyID,
			companyID:  &companyID,
			payload:    `{"job_id":10,"cleaner_id":30}`,
		},
		{
			name:    "legacy_personal",
			payload: `{"job_id":10,"cleaner_id":30}`,
		},
		{
			name:      "legacy_company",
			companyID: &companyID,
			payload:   `{"job_id":10,"cleaner_id":30}`,
		},
		{
			name:       "foreign_property_injection",
			propertyID: &propertyID,
			payload:    `{"job_id":10,"cleaner_id":30,"property_id":999}`,
		},
		{
			name:       "company_property_injection",
			propertyID: &propertyID,
			companyID:  &companyID,
			payload:    `{"job_id":10,"cleaner_id":30,"property_id":999}`,
		},
		{
			name:       "null_property_injection",
			propertyID: &propertyID,
			payload:    `{"job_id":10,"cleaner_id":30,"property_id":null}`,
		},
		{
			name:       "zero_property_injection",
			propertyID: &propertyID,
			payload:    `{"job_id":10,"cleaner_id":30,"property_id":0}`,
		},
		{
			name:    "legacy_property_injection",
			payload: `{"job_id":10,"cleaner_id":30,"property_id":999}`,
		},
		{
			name:       "duplicate_property_injection",
			propertyID: &propertyID,
			payload:    `{"job_id":10,"cleaner_id":30,"property_id":40,"property_id":999}`,
		},
		{
			name:       "camel_case_property_injection",
			propertyID: &propertyID,
			payload:    `{"job_id":10,"cleaner_id":30,"PropertyID":999}`,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			writes := 0

			repo := &mockRepository{
				createFn: func(
					ctx context.Context,
					booking *Booking,
				) error {
					writes++

					if !equalBookingAttributionID(
						booking.PropertyID,
						tt.propertyID,
					) {
						t.Fatal("request modified inherited property")
					}

					if !equalBookingAttributionID(
						booking.HiringCompanyID,
						tt.companyID,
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
					if id != 10 {
						t.Fatalf("unexpected job ID %d", id)
					}

					return &jobs.Job{
						ID:         10,
						ClientID:   5,
						CompanyID:  tt.companyID,
						PropertyID: tt.propertyID,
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

			authorizer := &bookingPropertyAuthorizerMock{}

			if tt.propertyID != nil {
				authorizer.property = &propertyprofiles.Property{
					ID:        *tt.propertyID,
					CompanyID: tt.companyID,
					IsActive:  true,
				}
			}

			service.SetBookingPropertyAuthorizer(authorizer)

			service.SetHiringCompanyAuthorizer(
				&recurringHiringCompanyAuthorizerMock{
					authorizeFn: func(
						ctx context.Context,
						id uint,
						userID uint,
					) (bool, error) {
						if tt.companyID == nil {
							t.Fatal("unexpected company authorization")
						}

						if id != *tt.companyID || userID != 5 {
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
				strings.NewReader(tt.payload),
			)

			req = requestWithUser(req, 5, "client")
			recorder := httptest.NewRecorder()

			handler.Create(recorder, req)

			if recorder.Code != http.StatusCreated {
				t.Fatalf(
					"expected HTTP 201, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if writes != 1 {
				t.Fatalf("expected one booking write, got %d", writes)
			}

			if tt.propertyID == nil {
				if authorizer.calls != 0 {
					t.Fatal("legacy booking performed property lookup")
				}
			} else {
				if authorizer.calls != 1 ||
					authorizer.propertyID != *tt.propertyID ||
					authorizer.userID != 5 {
					t.Fatal("incorrect property authorization")
				}
			}

			var body map[string]json.RawMessage

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&body,
			); err != nil {
				t.Fatalf("decode booking response: %v", err)
			}

			assertBookingPropertyJSON(t, body, tt.propertyID)
		})
	}
}

func TestHandler_GetByID_PropertyContract(t *testing.T) {
	propertyID := uint(40)
	companyID := uint(25)

	tests := []struct {
		name       string
		propertyID *uint
		companyID  *uint
	}{
		{"personal_property", &propertyID, nil},
		{"company_property", &propertyID, &companyID},
		{"legacy_personal", nil, nil},
		{"legacy_company", nil, &companyID},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			repo := &mockRepository{
				getByIDFn: func(
					ctx context.Context,
					id uint,
				) (*Booking, error) {
					return &Booking{
						ID:              id,
						JobID:           10,
						ClientID:        5,
						CleanerID:       30,
						PropertyID:      tt.propertyID,
						HiringCompanyID: tt.companyID,
						Status:          "confirmed",
					}, nil
				},
			}

			handler := newHandlerForTest(repo)

			req := requestWithBookingID(
				http.MethodGet,
				"/bookings/12",
				"12",
			)

			req = requestWithUser(req, 5, "client")
			recorder := httptest.NewRecorder()

			handler.GetByID(recorder, req)

			if recorder.Code != http.StatusOK {
				t.Fatalf(
					"expected HTTP 200, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			var body map[string]json.RawMessage

			if err := json.Unmarshal(
				recorder.Body.Bytes(),
				&body,
			); err != nil {
				t.Fatalf("decode booking response: %v", err)
			}

			assertBookingPropertyJSON(t, body, tt.propertyID)
		})
	}
}

func TestHandler_ListMine_PropertyContract(t *testing.T) {
	personalProperty := uint(40)
	companyProperty := uint(50)
	companyID := uint(25)

	repo := &mockRepository{
		listByUserIDFn: func(
			ctx context.Context,
			userID uint,
		) ([]Booking, error) {
			if userID != 5 {
				t.Fatalf("unexpected user ID %d", userID)
			}

			return []Booking{
				{
					ID:         1,
					ClientID:   5,
					CleanerID:  30,
					PropertyID: &personalProperty,
					Status:     "confirmed",
				},
				{
					ID:              2,
					ClientID:        5,
					CleanerID:       31,
					PropertyID:      &companyProperty,
					HiringCompanyID: &companyID,
					Status:          "pending",
				},
				{
					ID:        3,
					ClientID:  5,
					CleanerID: 32,
					Status:    "closed",
				},
				{
					ID:              4,
					ClientID:        5,
					CleanerID:       33,
					HiringCompanyID: &companyID,
					Status:          "closed",
				},
			}, nil
		},
	}

	handler := newHandlerForTest(repo)

	req := httptest.NewRequest(
		http.MethodGet,
		"/bookings/me",
		nil,
	)

	req = requestWithUser(req, 5, "client")
	recorder := httptest.NewRecorder()

	handler.ListMine(recorder, req)

	if recorder.Code != http.StatusOK {
		t.Fatalf(
			"expected HTTP 200, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	var body []map[string]json.RawMessage

	if err := json.Unmarshal(
		recorder.Body.Bytes(),
		&body,
	); err != nil {
		t.Fatalf("decode booking list: %v", err)
	}

	if len(body) != 4 {
		t.Fatalf("expected four bookings, got %d", len(body))
	}

	expected := []*uint{
		&personalProperty,
		&companyProperty,
		nil,
		nil,
	}

	for i, propertyID := range expected {
		assertBookingPropertyJSON(t, body[i], propertyID)
	}
}
