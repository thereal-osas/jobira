package profiles

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestHandler_GetPublic(t *testing.T) {
	serve := func(repo *MockRepository, id string) *httptest.ResponseRecorder {
		handler := NewHandler(NewService(repo))

		req := httptest.NewRequest(http.MethodGet, "/profiles/"+id, nil)
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add("userID", id)
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

		rec := httptest.NewRecorder()
		handler.GetPublic(rec, req)

		return rec
	}

	found := serve(&MockRepository{profile: &CleanerProfile{UserID: 7, FullName: "Colin Cleaner"}}, "7")
	if found.Code != http.StatusOK || !strings.Contains(found.Body.String(), `"full_name":"Colin Cleaner"`) {
		t.Fatalf("expected profile with name, got %d %s", found.Code, found.Body.String())
	}

	if missing := serve(&MockRepository{getByUserIDErr: ErrProfileNotFound}, "7"); missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", missing.Code)
	}

	if bad := serve(&MockRepository{}, "abc"); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", bad.Code)
	}
}
