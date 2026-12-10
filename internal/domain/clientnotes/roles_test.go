package clientnotes

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHandler_CleanersCannotUseNotes(t *testing.T) {
	handler := newHandlerForTest(&mockRepository{})

	for name, fn := range map[string]http.HandlerFunc{
		"Create":       handler.Create,
		"GetByCleaner": handler.GetByCleaner,
		"Update":       handler.Update,
		"Delete":       handler.Delete,
	} {
		t.Run(name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"note":"x"}`))
			req = requestWithUser(req, 5, "cleaner")

			recorder := httptest.NewRecorder()
			fn(recorder, req)

			if recorder.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
			}
		})
	}
}
