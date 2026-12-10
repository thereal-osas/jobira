package waitlist

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func newTestHandler(repo *mockRepository) *Handler {
	return NewHandler(newTestService(repo, &mockEmail{}))
}

func TestHandler_Join(t *testing.T) {
	handler := newTestHandler(&mockRepository{})

	join := func(body string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/waitlist", strings.NewReader(body))
		recorder := httptest.NewRecorder()
		handler.Join(recorder, req)
		return recorder
	}

	created := join(`{"email":"ann@example.com","role":"cleaner","postcode":"M1 1AE"}`)
	if created.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", created.Code, created.Body.String())
	}

	var status Status
	if err := json.Unmarshal(created.Body.Bytes(), &status); err != nil || status.Position != 1 || status.ReferralCode == "" {
		t.Fatalf("unexpected body %s (%v)", created.Body.String(), err)
	}

	if again := join(`{"email":"ann@example.com","role":"cleaner"}`); again.Code != http.StatusOK || !strings.Contains(again.Body.String(), `"already_joined":true`) {
		t.Fatalf("expected 200 already_joined, got %d: %s", again.Code, again.Body.String())
	}

	if bad := join(`{"email":"nope","role":"cleaner"}`); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", bad.Code)
	}

	if bad := join(`not json`); bad.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", bad.Code)
	}
}

func TestHandler_Status(t *testing.T) {
	repo := &mockRepository{signups: []Signup{{ID: 1, Email: "ann@example.com", Role: "client", ReferralCode: "ABCD2345"}}}
	handler := newTestHandler(repo)

	status := func(code string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/waitlist/"+code, nil)
		routeContext := chi.NewRouteContext()
		routeContext.URLParams.Add("code", code)
		req = req.WithContext(context.WithValue(req.Context(), chi.RouteCtxKey, routeContext))

		recorder := httptest.NewRecorder()
		handler.Status(recorder, req)
		return recorder
	}

	if ok := status("abcd2345"); ok.Code != http.StatusOK || !strings.Contains(ok.Body.String(), `"position":1`) {
		t.Fatalf("expected 200, got %d: %s", ok.Code, ok.Body.String())
	}

	if missing := status("ZZZZ9999"); missing.Code != http.StatusNotFound {
		t.Fatalf("expected 404, got %d", missing.Code)
	}
}

func TestHandler_List_InvalidLimit(t *testing.T) {
	handler := newTestHandler(&mockRepository{})

	req := httptest.NewRequest(http.MethodGet, "/admin/waitlist?limit=abc", nil)
	recorder := httptest.NewRecorder()
	handler.List(recorder, req)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("expected 400, got %d", recorder.Code)
	}
}

func TestHandler_Export_EscapesFormulas(t *testing.T) {
	repo := &mockRepository{signups: []Signup{{ID: 1, Email: "ann@example.com", FullName: "=HYPERLINK(\"x\")", Role: "client", ReferralCode: "ABCD2345"}}}
	handler := newTestHandler(repo)

	req := httptest.NewRequest(http.MethodGet, "/admin/waitlist/export", nil)
	recorder := httptest.NewRecorder()
	handler.Export(recorder, req)

	if recorder.Code != http.StatusOK || !strings.HasPrefix(recorder.Header().Get("Content-Type"), "text/csv") {
		t.Fatalf("expected CSV, got %d %s", recorder.Code, recorder.Header().Get("Content-Type"))
	}

	rows, err := csv.NewReader(recorder.Body).ReadAll()
	if err != nil || len(rows) != 2 {
		t.Fatalf("expected header and one row, got %v (%v)", rows, err)
	}

	if rows[1][2] != `'=HYPERLINK("x")` {
		t.Fatalf("expected escaped formula, got %q", rows[1][2])
	}
}
