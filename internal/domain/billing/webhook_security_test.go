package billing

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWebhookSecurityRejectsOversizedBody(t *testing.T) {
	handler := NewHandler(nil)

	body := strings.Repeat(
		"x",
		int(maxStripeWebhookBodyBytes)+1,
	)

	req := httptest.NewRequest(
		http.MethodPost,
		"/stripe/webhook",
		strings.NewReader(body),
	)

	recorder := httptest.NewRecorder()

	handler.StripeWebhook(recorder, req)

	if recorder.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf(
			"expected 413, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}
}

func TestWebhookSecurityRejectsInvalidSignature(t *testing.T) {
	service := NewService(
		nil,
		StripeConfig{
			WebhookSecret: "whsec_test_only",
		},
		nil,
		nil,
	)

	handler := NewHandler(service)

	cases := []struct {
		name      string
		signature string
	}{
		{
			name: "missing signature",
		},
		{
			name:      "forged signature",
			signature: "t=123,v1=invalid",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(
				http.MethodPost,
				"/stripe/webhook",
				strings.NewReader(`{"id":"evt_test"}`),
			)

			if tc.signature != "" {
				req.Header.Set(
					"Stripe-Signature",
					tc.signature,
				)
			}

			recorder := httptest.NewRecorder()

			handler.StripeWebhook(recorder, req)

			if recorder.Code != http.StatusBadRequest {
				t.Fatalf(
					"expected 400, got %d",
					recorder.Code,
				)
			}

			if !strings.Contains(
				recorder.Body.String(),
				"invalid webhook event",
			) {
				t.Fatal("expected safe webhook error")
			}

			if strings.Contains(
				recorder.Body.String(),
				"whsec_test_only",
			) {
				t.Fatal("webhook secret exposed")
			}
		})
	}
}

func TestWebhookSecurityMetadataIDs(t *testing.T) {
	invalidValues := []string{
		"",
		"0",
		"-1",
		"abc",
		"1.5",
		" 1",
		"18446744073709551616",
	}

	for _, value := range invalidValues {
		t.Run("invalid_"+value, func(t *testing.T) {
			id, err := metadataUint(
				map[string]string{"user_id": value},
				"user_id",
			)

			if id != 0 || !errors.Is(err, ErrInvalidInput) {
				t.Fatalf(
					"expected invalid input for %q, got %d, %v",
					value,
					id,
					err,
				)
			}
		})
	}

	id, err := metadataUint(
		map[string]string{"user_id": "42"},
		"user_id",
	)

	if err != nil || id != 42 {
		t.Fatalf("expected valid ID 42, got %d, %v", id, err)
	}
}
