package bookings

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestConfirmWithProviderHandler_InvalidJSON(t *testing.T) {
	handler := newHandlerForTest(&mockRepository{})

	req := requestWithBookingID(
		http.MethodPatch,
		"/bookings/10/confirm",
		"10",
	)
	req.Body = http.NoBody
	req.Body = httptest.NewRequest(
		http.MethodPatch,
		"/bookings/10/confirm",
		strings.NewReader(`{"provider_company_id":`),
	).Body

	req = requestWithUser(req, 30, "cleaner")

	rec := httptest.NewRecorder()
	handler.Confirm(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d: %s", rec.Code, rec.Body.String())
	}
}

func TestConfirmWithProviderHandler_ValidCompanyJSON(t *testing.T) {
	var confirmed bool
	var receivedCompanyID *uint

	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			status := "pending"
			if confirmed {
				status = "confirmed"
			}

			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    status,
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			companyID *uint,
		) error {
			receivedCompanyID = companyID
			confirmed = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	service.SetCompanyAttribution(&mockBookingCompanyAttribution{})

	handler := NewHandler(service)

	req := requestWithBookingID(
		http.MethodPatch,
		"/bookings/10/confirm",
		"10",
	)
	req.Body = httptest.NewRequest(
		http.MethodPatch,
		"/bookings/10/confirm",
		strings.NewReader(`{"provider_company_id":25}`),
	).Body

	req = requestWithUser(req, 30, "cleaner")

	rec := httptest.NewRecorder()
	handler.Confirm(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}

	if receivedCompanyID == nil || *receivedCompanyID != 25 {
		t.Fatalf("expected provider company 25, got %v", receivedCompanyID)
	}
}

func TestConfirmWithProviderHandler_EmptyBody(t *testing.T) {
	var confirmed bool

	repo := &mockRepository{
		getByIDFn: func(_ context.Context, id uint) (*Booking, error) {
			status := "pending"
			if confirmed {
				status = "confirmed"
			}

			return &Booking{
				ID:        id,
				ClientID:  20,
				CleanerID: 30,
				Status:    status,
			}, nil
		},
		confirmWithProviderFn: func(
			_ context.Context,
			_ uint,
			companyID *uint,
		) error {
			if companyID != nil {
				t.Fatal("expected nil provider company")
			}
			confirmed = true
			return nil
		},
	}

	service := NewService(repo, nil, nil, nil, nil, nil, nil)
	handler := NewHandler(service)

	req := requestWithBookingID(
		http.MethodPatch,
		"/bookings/10/confirm",
		"10",
	)
	req = requestWithUser(req, 30, "cleaner")

	rec := httptest.NewRecorder()
	handler.Confirm(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
}
