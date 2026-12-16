package middleware

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	jwtsecurity "github.com/rodrigueghenda/jobira/internal/security/jwt"
)

func launchTestHandler(gate *LaunchGate) http.Handler {
	return gate.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Echo the body so tests can check a peeked body is still intact.
		body, _ := io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(body)
	}))
}

func launchRequest(t *testing.T, handler http.Handler, method, path, body, token string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, req)
	return recorder
}

func TestLaunchGate_LiveModeLetsEverythingThrough(t *testing.T) {
	handler := launchTestHandler(NewLaunchGate(false, jwtsecurity.NewIssuer("secret"), nil))

	if got := launchRequest(t, handler, http.MethodGet, "/jobs", "", "").Code; got != http.StatusOK {
		t.Fatalf("expected 200 in live mode, got %d", got)
	}
}

func TestLaunchGate_WaitlistModeOpenRoutes(t *testing.T) {
	handler := launchTestHandler(NewLaunchGate(true, jwtsecurity.NewIssuer("secret"), nil))

	open := []struct{ method, path string }{
		{http.MethodGet, "/health"},
		{http.MethodGet, "/ready"},
		{http.MethodGet, "/launch"},
		{http.MethodPost, "/waitlist"},
		{http.MethodGet, "/waitlist/ABCD2345"},
		{http.MethodPost, "/auth/login"},
		{http.MethodOptions, "/jobs"},
	}
	for _, route := range open {
		if got := launchRequest(t, handler, route.method, route.path, "{}", "").Code; got != http.StatusOK {
			t.Fatalf("%s %s: expected 200, got %d", route.method, route.path, got)
		}
	}

	closed := []struct{ method, path string }{
		{http.MethodGet, "/jobs"},
		{http.MethodPost, "/auth/register"},
		{http.MethodGet, "/admin/waitlist"},
		{http.MethodPost, "/stripe/webhook"},
		{http.MethodGet, "/profiles/search"},
	}
	for _, route := range closed {
		if got := launchRequest(t, handler, route.method, route.path, `{"email":"someone@example.com"}`, "").Code; got != http.StatusForbidden {
			t.Fatalf("%s %s: expected 403, got %d", route.method, route.path, got)
		}
	}
}

func TestLaunchGate_AdminAndTeamTokensGetFullAccess(t *testing.T) {
	issuer := jwtsecurity.NewIssuer("secret")
	handler := launchTestHandler(NewLaunchGate(true, issuer, []string{" Dev@Jobira.co.uk "}))

	admin, _ := issuer.Generate(1, "boss@example.com", "admin")
	team, _ := issuer.Generate(2, "dev@jobira.co.uk", "client")
	outsider, _ := issuer.Generate(3, "visitor@example.com", "client")

	for name, token := range map[string]string{"admin": admin, "team": team} {
		if got := launchRequest(t, handler, http.MethodGet, "/jobs", "", token).Code; got != http.StatusOK {
			t.Fatalf("%s token: expected 200, got %d", name, got)
		}
	}

	if got := launchRequest(t, handler, http.MethodGet, "/jobs", "", outsider).Code; got != http.StatusForbidden {
		t.Fatalf("non-team token: expected 403, got %d", got)
	}

	if got := launchRequest(t, handler, http.MethodGet, "/jobs", "", "not-a-token").Code; got != http.StatusForbidden {
		t.Fatalf("invalid token: expected 403, got %d", got)
	}

	forged, _ := jwtsecurity.NewIssuer("other-secret").Generate(4, "dev@jobira.co.uk", "admin")
	if got := launchRequest(t, handler, http.MethodGet, "/jobs", "", forged).Code; got != http.StatusForbidden {
		t.Fatalf("token signed with another secret: expected 403, got %d", got)
	}
}

func TestLaunchGate_OnlyTeamEmailsCanRegister(t *testing.T) {
	handler := launchTestHandler(NewLaunchGate(true, jwtsecurity.NewIssuer("secret"), []string{"dev@jobira.co.uk"}))

	body := `{"email":"DEV@jobira.co.uk","password":"x"}`
	recorder := launchRequest(t, handler, http.MethodPost, "/auth/register", body, "")
	if recorder.Code != http.StatusOK {
		t.Fatalf("team sign-up: expected 200, got %d", recorder.Code)
	}
	if recorder.Body.String() != body {
		t.Fatalf("the handler should still receive the full body, got %q", recorder.Body.String())
	}

	if got := launchRequest(t, handler, http.MethodPost, "/auth/register", `{"email":"visitor@example.com"}`, "").Code; got != http.StatusForbidden {
		t.Fatalf("non-team sign-up: expected 403, got %d", got)
	}
}

func TestLaunchGate_LaunchStatus(t *testing.T) {
	issuer := jwtsecurity.NewIssuer("secret")
	gate := NewLaunchGate(true, issuer, []string{"dev@jobira.co.uk"})
	team, _ := issuer.Generate(2, "dev@jobira.co.uk", "client")

	read := func(token string) map[string]any {
		req := httptest.NewRequest(http.MethodGet, "/launch", nil)
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		recorder := httptest.NewRecorder()
		gate.LaunchStatus(recorder, req)
		var body map[string]any
		if err := json.Unmarshal(recorder.Body.Bytes(), &body); err != nil {
			t.Fatalf("bad JSON: %v", err)
		}
		return body
	}

	if body := read(""); body["mode"] != "waitlist" || body["full_access"] != false {
		t.Fatalf("visitor: unexpected status %v", body)
	}
	if body := read(team); body["full_access"] != true {
		t.Fatalf("team: expected full access, got %v", body)
	}

	live := NewLaunchGate(false, issuer, nil)
	recorder := httptest.NewRecorder()
	live.LaunchStatus(recorder, httptest.NewRequest(http.MethodGet, "/launch", nil))
	if !strings.Contains(recorder.Body.String(), `"mode":"live"`) || !strings.Contains(recorder.Body.String(), `"full_access":true`) {
		t.Fatalf("live: unexpected status %s", recorder.Body.String())
	}
}
