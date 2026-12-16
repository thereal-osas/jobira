package app

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestJobiraCORSAcceptance(t *testing.T) {
	t.Setenv(
		"JOBIRA_CORS_ORIGINS",
		"http://localhost:3000,*",
	)

	cases := []struct {
		name             string
		origin           string
		method           string
		requestedMethod  string
		requestedHeaders string
		status           int
		allowed          bool
		downstream       bool
	}{
		{"01_production", "https://jobira.co.uk", "GET", "", "", 200, true, true},
		{"02_www", "https://www.jobira.co.uk", "GET", "", "", 200, true, true},
		{"03_vercel", "https://jobira-two.vercel.app", "GET", "", "", 200, true, true},
		{"04_local_configured", "http://localhost:3000", "GET", "", "", 200, true, true},
		{"05_unknown_origin", "https://unknown.example", "GET", "", "", 200, false, true},
		{"06_spoofed_domain", "https://jobira.co.uk.example", "GET", "", "", 200, false, true},
		{"07_no_origin", "", "GET", "", "", 200, false, true},
		{"08_authenticated_preflight", "https://jobira.co.uk", "OPTIONS", "POST", "Authorization, Content-Type", 204, true, false},
		{"09_patch_preflight", "https://jobira.co.uk", "OPTIONS", "PATCH", "Authorization", 204, true, false},
		{"10_unknown_preflight", "https://unknown.example", "OPTIONS", "POST", "", 403, false, false},
		{"11_invalid_method", "https://jobira.co.uk", "OPTIONS", "TRACE", "", 403, false, false},
		{"12_invalid_header", "https://jobira.co.uk", "OPTIONS", "POST", "X-Unknown", 403, false, false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			called := false

			handler := jobiraCORS(http.HandlerFunc(
				func(w http.ResponseWriter, r *http.Request) {
					called = true
					w.WriteHeader(http.StatusOK)
				},
			))

			req := httptest.NewRequest(tc.method, "/jobs", nil)

			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}

			if tc.requestedMethod != "" {
				req.Header.Set(
					"Access-Control-Request-Method",
					tc.requestedMethod,
				)
			}

			if tc.requestedHeaders != "" {
				req.Header.Set(
					"Access-Control-Request-Headers",
					tc.requestedHeaders,
				)
			}

			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)

			if rec.Code != tc.status {
				t.Fatalf("status=%d expected=%d", rec.Code, tc.status)
			}

			actual := rec.Header().Get("Access-Control-Allow-Origin")

			if tc.allowed && actual != tc.origin {
				t.Fatal("allowed origin missing")
			}

			if !tc.allowed && actual != "" {
				t.Fatal("unexpected allowed origin")
			}

			if called != tc.downstream {
				t.Fatal("unexpected downstream execution")
			}

			if actual == "*" {
				t.Fatal("wildcard origin prohibited")
			}

			if rec.Header().Get("Access-Control-Allow-Credentials") != "" {
				t.Fatal("unexpected credential permission")
			}
		})
	}
}
