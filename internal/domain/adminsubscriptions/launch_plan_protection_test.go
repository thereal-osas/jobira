package adminsubscriptions

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLaunchPlanProtection(t *testing.T) {
	h := &Handler{}

	cases := []struct {
		name    string
		method  string
		handler http.HandlerFunc
		body    string
	}{
		{
			name:    "disable_plan_blocked",
			method:  http.MethodDelete,
			handler: h.DisablePlan,
		},
		{
			name:    "price_change_blocked",
			method:  http.MethodPut,
			handler: h.UpdatePlan,
			body:    `{"price_pence":1}`,
		},
		{
			name:    "deactivation_through_update_blocked",
			method:  http.MethodPut,
			handler: h.UpdatePlan,
			body:    `{"is_active":false}`,
		},
		{
			name:    "benefit_change_blocked",
			method:  http.MethodPut,
			handler: h.UpdatePlan,
			body:    `{"application_limit":0}`,
		},
		{
			name:    "reactivation_blocked",
			method:  http.MethodPut,
			handler: h.UpdatePlan,
			body:    `{"is_active":true}`,
		},
		{
			name:    "billing_interval_change_blocked",
			method:  http.MethodPut,
			handler: h.UpdatePlan,
			body:    `{"billing_interval":"year"}`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(
				tc.method,
				"/plans/1",
				strings.NewReader(tc.body),
			)

			recorder := httptest.NewRecorder()

			tc.handler.ServeHTTP(recorder, req)

			if recorder.Code != http.StatusConflict {
				t.Fatalf(
					"expected 409, got %d: %s",
					recorder.Code,
					recorder.Body.String(),
				)
			}

			if !strings.Contains(
				recorder.Body.String(),
				"temporarily restricted",
			) {
				t.Fatal("missing launch restriction response")
			}
		})
	}
}
