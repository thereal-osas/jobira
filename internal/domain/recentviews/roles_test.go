package recentviews

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestHandler_RoleChecks(t *testing.T) {
	handler := newHandlerForTest(&mockRepository{})

	tests := []struct {
		name    string
		role    string
		handler http.HandlerFunc
		param   bool
	}{
		{name: "cleaner cannot record a view", role: "cleaner", handler: handler.RecordView, param: true},
		{name: "cleaner has no recent views", role: "cleaner", handler: handler.ListMine},
		{name: "client has no profile view analytics", role: "client", handler: handler.GetMyProfileViewAnalytics},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodGet, "/", nil)
			if tt.param {
				req = requestWithURLParam(req, "cleanerID", "8")
			}
			req = requestWithUser(req, 5, tt.role)

			recorder := httptest.NewRecorder()
			tt.handler(recorder, req)

			if recorder.Code != http.StatusForbidden {
				t.Fatalf("expected status %d, got %d", http.StatusForbidden, recorder.Code)
			}
		})
	}
}
