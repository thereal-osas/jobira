package bookings

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func rateAgreementHTTPTestRequest(
	method, path, bookingID, body string,
	userID uint,
) *http.Request {
	if path == "" {
		path = "/bookings/" + bookingID + "/rate-agreement"
	}

	req := httptest.NewRequest(method, path, strings.NewReader(body))

	routeCtx := chi.NewRouteContext()
	routeCtx.URLParams.Add("bookingID", bookingID)

	req = req.WithContext(context.WithValue(
		req.Context(),
		chi.RouteCtxKey,
		routeCtx,
	))

	if userID != 0 {
		role := "client"
		if userID == 30 {
			role = "cleaner"
		}
		req = requestWithUser(req, userID, role)
	}

	return req
}

func TestRateAgreementHTTP_Security(t *testing.T) {
	validUpdate := `{
        "expected_version":0,
        "amount_pence":1500,
        "currency":"GBP",
        "rate_type":"hourly",
        "payment_method":"bank_transfer"
    }`

	tests := []struct {
		name     string
		method   string
		path     string
		booking  string
		body     string
		userID   uint
		status   string
		wantCode int
	}{
		{
			name:     "unauthenticated get",
			method:   http.MethodGet,
			path:     "/bookings/10/rate-agreement",
			booking:  "10",
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "unauthenticated update",
			method:   http.MethodPut,
			path:     "/bookings/10/rate-agreement",
			booking:  "10",
			body:     validUpdate,
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "unauthenticated approval",
			method:   http.MethodPost,
			path:     "/bookings/10/rate-agreement/approve",
			booking:  "10",
			body:     `{"expected_version":1}`,
			wantCode: http.StatusUnauthorized,
		},
		{
			name:     "invalid booking id",
			method:   http.MethodGet,
			booking:  "invalid",
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "zero booking id",
			method:   http.MethodGet,
			booking:  "0",
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "malformed update json",
			method:   http.MethodPut,
			booking:  "10",
			body:     `{"amount_pence":`,
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "unknown update field",
			method:   http.MethodPut,
			booking:  "10",
			body:     `{"unexpected":true}`,
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "multiple json objects",
			method:   http.MethodPut,
			booking:  "10",
			body:     `{} {}`,
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "missing approval version",
			method:   http.MethodPost,
			booking:  "10",
			body:     `{}`,
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:    "negative update version",
			method:  http.MethodPut,
			booking: "10",
			body: `{
                "expected_version":-1,
                "amount_pence":1500,
                "rate_type":"hourly",
                "payment_method":"cash"
            }`,
			userID:   20,
			wantCode: http.StatusBadRequest,
		},
		{
			name:     "unrelated user get",
			method:   http.MethodGet,
			booking:  "10",
			userID:   99,
			wantCode: http.StatusForbidden,
		},
		{
			name:     "unrelated user update",
			method:   http.MethodPut,
			booking:  "10",
			body:     validUpdate,
			userID:   99,
			wantCode: http.StatusForbidden,
		},
		{
			name:     "unrelated user approve",
			method:   http.MethodPost,
			booking:  "10",
			body:     `{"expected_version":1}`,
			userID:   99,
			wantCode: http.StatusForbidden,
		},
		{
			name:     "confirmed booking cannot update",
			method:   http.MethodPut,
			booking:  "10",
			body:     validUpdate,
			userID:   20,
			status:   "confirmed",
			wantCode: http.StatusConflict,
		},
		{
			name:     "confirmed booking cannot approve",
			method:   http.MethodPost,
			booking:  "10",
			body:     `{"expected_version":1}`,
			userID:   30,
			status:   "confirmed",
			wantCode: http.StatusConflict,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			status := tc.status
			if status == "" {
				status = "pending"
			}

			service := newRateAgreementTestService(
				status,
				&mockRateAgreementRepository{},
			)
			handler := NewHandler(service)

			req := rateAgreementHTTPTestRequest(
				tc.method,
				tc.path,
				tc.booking,
				tc.body,
				tc.userID,
			)

			recorder := httptest.NewRecorder()

			switch tc.method {
			case http.MethodGet:
				handler.GetRateAgreement(recorder, req)
			case http.MethodPut:
				handler.UpsertRateAgreement(recorder, req)
			case http.MethodPost:
				handler.ApproveRateAgreement(recorder, req)
			}

			if recorder.Code != tc.wantCode {
				t.Fatalf(
					"expected %d, got %d: %s",
					tc.wantCode,
					recorder.Code,
					recorder.Body.String(),
				)
			}
		})
	}
}

func TestRateAgreementHTTP_SuccessAndConflict(t *testing.T) {
	agreement := &RateAgreement{
		ID:          1,
		BookingID:   10,
		AmountPence: 1500,
		Currency:    "GBP",
		RateType:    RateTypeHourly,
		Version:     1,
	}

	repo := &mockRateAgreementRepository{
		getFn: func(
			_ context.Context,
			bookingID uint,
		) (*RateAgreement, error) {
			if bookingID != 10 {
				t.Fatal("incorrect booking id")
			}
			return agreement, nil
		},
		upsertFn: func(
			_ context.Context,
			bookingID, userID uint,
			version int,
			req UpsertRateAgreementRequest,
		) (*RateAgreement, error) {
			if bookingID != 10 || userID != 20 ||
				version != 0 || req.AmountPence != 1500 {
				t.Fatal("incorrect update arguments")
			}
			return agreement, nil
		},
		approveFn: func(
			_ context.Context,
			bookingID, userID uint,
			version int,
		) (*RateAgreement, error) {
			if bookingID != 10 || userID != 30 {
				t.Fatal("incorrect approval identity")
			}
			if version != 1 {
				return nil, ErrRateAgreementConflict
			}
			return agreement, nil
		},
	}

	handler := NewHandler(newRateAgreementTestService("pending", repo))

	tests := []struct {
		name     string
		method   string
		path     string
		body     string
		userID   uint
		wantCode int
	}{
		{
			name:     "client reads agreement",
			method:   http.MethodGet,
			path:     "/bookings/10/rate-agreement",
			userID:   20,
			wantCode: http.StatusOK,
		},
		{
			name:   "client creates proposal",
			method: http.MethodPut,
			path:   "/bookings/10/rate-agreement",
			body: `{
                "expected_version":0,
                "amount_pence":1500,
                "currency":"GBP",
                "rate_type":"hourly",
                "payment_method":"bank_transfer"
            }`,
			userID:   20,
			wantCode: http.StatusOK,
		},
		{
			name:     "cleaner approves current version",
			method:   http.MethodPost,
			path:     "/bookings/10/rate-agreement/approve",
			body:     `{"expected_version":1}`,
			userID:   30,
			wantCode: http.StatusOK,
		},
		{
			name:     "cleaner submits stale version",
			method:   http.MethodPost,
			path:     "/bookings/10/rate-agreement/approve",
			body:     `{"expected_version":2}`,
			userID:   30,
			wantCode: http.StatusConflict,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			req := rateAgreementHTTPTestRequest(
				tc.method, tc.path, "10", tc.body, tc.userID,
			)
			recorder := httptest.NewRecorder()

			switch tc.method {
			case http.MethodGet:
				handler.GetRateAgreement(recorder, req)
			case http.MethodPut:
				handler.UpsertRateAgreement(recorder, req)
			case http.MethodPost:
				handler.ApproveRateAgreement(recorder, req)
			}

			if recorder.Code != tc.wantCode {
				t.Fatalf(
					"expected %d, got %d: %s",
					tc.wantCode,
					recorder.Code,
					recorder.Body.String(),
				)
			}
		})
	}
}

func TestRateAgreementHTTP_MissingAgreement(t *testing.T) {
	repo := &mockRateAgreementRepository{
		getFn: func(
			context.Context, uint,
		) (*RateAgreement, error) {
			return nil, ErrRateAgreementNotFound
		},
	}

	handler := NewHandler(newRateAgreementTestService("pending", repo))
	req := rateAgreementHTTPTestRequest(
		http.MethodGet,
		"/bookings/10/rate-agreement",
		"10",
		"",
		20,
	)

	recorder := httptest.NewRecorder()
	handler.GetRateAgreement(recorder, req)

	if recorder.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", recorder.Code)
	}
}

func TestRateAgreementHTTP_InternalError(t *testing.T) {
	repo := &mockRateAgreementRepository{
		getFn: func(
			context.Context, uint,
		) (*RateAgreement, error) {
			return nil, errors.New("database unavailable")
		},
	}

	handler := NewHandler(newRateAgreementTestService("pending", repo))
	req := rateAgreementHTTPTestRequest(
		http.MethodGet,
		"/bookings/10/rate-agreement",
		"10",
		"",
		20,
	)

	recorder := httptest.NewRecorder()
	handler.GetRateAgreement(recorder, req)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", recorder.Code)
	}

	if strings.Contains(recorder.Body.String(), "database unavailable") {
		t.Fatal("internal database error leaked to client")
	}
}
