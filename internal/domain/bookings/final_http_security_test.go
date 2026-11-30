package bookings

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestFinalBookingHTTPSecurity(t *testing.T) {
	databaseErr := errors.New(
		"database failed: confidential internal details",
	)

	tests := []struct {
		name             string
		err              error
		status           int
		message          string
		forbiddenMessage string
	}{
		{
			"duplicate_booking",
			ErrBookingExists,
			http.StatusConflict,
			ErrBookingExists.Error(),
			"",
		},
		{
			"schedule_conflict",
			ErrBookingConflict,
			http.StatusConflict,
			ErrBookingConflict.Error(),
			"",
		},
		{
			"database_error_sanitized",
			databaseErr,
			http.StatusInternalServerError,
			"booking creation failed",
			databaseErr.Error(),
		},
		{
			"authorization_denied",
			ErrForbidden,
			http.StatusForbidden,
			"forbidden",
			"",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			calls := 0

			repo := &mockRepository{
				createFn: func(
					ctx context.Context,
					booking *Booking,
				) error {
					calls++

					if booking.ClientID != 5 ||
						booking.JobID != 3 ||
						booking.CleanerID != 8 {
						t.Fatalf(
							"incorrect booking attribution: %+v",
							booking,
						)
					}

					return tt.err
				},
			}

			handler := newHandlerForTest(repo)

			req := httptest.NewRequest(
				http.MethodPost,
				"/bookings",
				strings.NewReader(
					`{"job_id":3,"cleaner_id":8}`,
				),
			)

			req = requestWithUser(req, 5, "client")
			recorder := httptest.NewRecorder()

			handler.Create(recorder, req)

			if recorder.Code != tt.status {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tt.status,
					recorder.Code,
					recorder.Body.String(),
				)
			}

			body := recorder.Body.String()

			if !strings.Contains(body, tt.message) {
				t.Fatalf(
					"expected message %q, got %s",
					tt.message, body,
				)
			}

			if tt.forbiddenMessage != "" &&
				strings.Contains(body, tt.forbiddenMessage) {
				t.Fatal("internal database error exposed")
			}

			if calls != 1 {
				t.Fatalf(
					"expected one repository call, got %d",
					calls,
				)
			}
		})
	}
}
