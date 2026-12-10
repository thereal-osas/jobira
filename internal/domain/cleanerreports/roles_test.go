package cleanerreports

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler_CleanersCannotReportCleaners(t *testing.T) {
	handler := NewHandler(NewService(&mockRepository{}))

	for name, fn := range map[string]http.HandlerFunc{
		"Create":   handler.Create,
		"ListMine": handler.ListMine,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"reason":"x"}`))
			req = cleanerReportsRequestWithIdentity(req, 5, "cleaner")

			recorder := httptest.NewRecorder()
			fn(recorder, req)

			if recorder.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
			}
		})
	}
}
