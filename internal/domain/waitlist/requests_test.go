package waitlist

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func adminRequest(method, id string, signedIn bool) *http.Request {
	req := httptest.NewRequest(method, "/admin/waitlist/"+id, nil)
	routeContext := chi.NewRouteContext()
	routeContext.URLParams.Add("id", id)
	ctx := context.WithValue(req.Context(), chi.RouteCtxKey, routeContext)
	if signedIn {
		ctx = identity.WithUser(ctx, identity.UserIdentity{UserID: 9, Role: "admin"})
	}
	return req.WithContext(ctx)
}

func TestHandler_RemoveAndStopMarketing(t *testing.T) {
	repo := &mockRepository{signups: []Signup{
		{ID: 1, Email: "ann@example.com", MarketingConsent: true},
		{ID: 2, Email: "bob@example.com", MarketingConsent: true},
	}}
	handler := newTestHandler(repo)

	send := func(do http.HandlerFunc, req *http.Request) int {
		rec := httptest.NewRecorder()
		do(rec, req)
		return rec.Code
	}

	if code := send(handler.StopMarketing, adminRequest(http.MethodPost, "2", true)); code != http.StatusNoContent || repo.signups[1].MarketingConsent {
		t.Fatalf("stop marketing: got %d, consent %v", code, repo.signups[1].MarketingConsent)
	}

	if code := send(handler.Remove, adminRequest(http.MethodDelete, "1", true)); code != http.StatusNoContent || len(repo.signups) != 1 || repo.signups[0].ID != 2 {
		t.Fatalf("remove: got %d, left %+v", code, repo.signups)
	}

	for name, code := range map[string]int{
		"already gone": send(handler.Remove, adminRequest(http.MethodDelete, "1", true)),
		"bad id":       send(handler.Remove, adminRequest(http.MethodDelete, "x", true)),
		"not signed":   send(handler.Remove, adminRequest(http.MethodDelete, "2", false)),
	} {
		want := map[string]int{"already gone": 404, "bad id": 400, "not signed": 401}[name]
		if code != want {
			t.Errorf("%s: got %d, want %d", name, code, want)
		}
	}
}
