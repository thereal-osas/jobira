package billing

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type webhookHTTPFailureRepository struct {
	MockRepository
}

func (r *webhookHTTPFailureRepository) ClaimWebhookEvent(
	ctx context.Context,
	eventID string,
	eventType string,
	token string,
) (bool, error) {
	return false, errors.New("private_database_error_test")
}

func TestFinalWebhookHTTPErrorSanitisation(t *testing.T) {
	repo := &webhookHTTPFailureRepository{}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)
	handler := NewHandler(service)

	payload := stripeEventPayload(
		"invoice.paid",
		`{"id":"in_security_test","object":"invoice"}`,
	)

	request := httptest.NewRequest(
		http.MethodPost,
		"/stripe/webhook",
		bytes.NewReader(payload),
	)

	request.Header.Set(
		"Stripe-Signature",
		signedStripeWebhook(payload, cfg.WebhookSecret).Header,
	)

	recorder := httptest.NewRecorder()

	handler.StripeWebhook(recorder, request)

	if recorder.Code != http.StatusInternalServerError {
		t.Fatalf(
			"expected HTTP 500, got %d: %s",
			recorder.Code,
			recorder.Body.String(),
		)
	}

	if strings.Contains(
		recorder.Body.String(),
		"private_database_error_test",
	) {
		t.Fatal("internal database error exposed")
	}

	if !strings.Contains(
		recorder.Body.String(),
		"webhook processing failed",
	) {
		t.Fatal("expected sanitised webhook error")
	}
}

func finalWebhookPayload(
	t *testing.T,
	eventID string,
	eventType string,
	object string,
) []byte {
	t.Helper()

	payload := stripeEventPayload(eventType, object)

	var event map[string]json.RawMessage

	if err := json.Unmarshal(payload, &event); err != nil {
		t.Fatal(err)
	}

	encodedID, err := json.Marshal(eventID)
	if err != nil {
		t.Fatal(err)
	}

	event["id"] = encodedID

	result, err := json.Marshal(event)
	if err != nil {
		t.Fatal(err)
	}

	return result
}

func TestFinalWebhookInvoiceBeforeCheckout(t *testing.T) {
	repo := &MockRepository{
		planByPrice: &BillingPlan{ID: 2, StripePriceID: activationFixturePriceID},
		plan: &BillingPlan{
			ID:            2,
			StripePriceID: activationFixturePriceID,
		},

		updateRenewalErr:   ErrSubscriptionNotFound,
		checkoutSessionErr: ErrCheckoutSessionNotFound,
		markCompleteResult: true,
	}

	cfg := checkoutConfig()
	cfg.WebhookSecret = "whsec_test"

	service := NewService(repo, cfg, nil, nil)

	start := time.Now().UTC()
	end := start.AddDate(0, 1, 0)

	service.subscriptionRetriever = &MockStripeSubscriptionRetriever{
		subscription: activationPriceFixture(start, end),
	}

	ctx := context.Background()

	invoice := finalWebhookPayload(
		t,
		"evt_invoice_first",
		"invoice.paid",
		`{
            "id":"in_123",
            "object":"invoice",
            "customer":"cus_123",
            "parent":{
                "type":"subscription_details",
                "subscription_details":{
                    "subscription":"sub_123"
                }
            }
        }`,
	)

	deliver := func(payload []byte) error {
		return service.HandleWebhook(
			ctx,
			payload,
			signedStripeWebhook(
				payload,
				cfg.WebhookSecret,
			).Header,
		)
	}

	err := deliver(invoice)

	if !errors.Is(err, ErrCheckoutSessionNotFound) {
		t.Fatalf(
			"expected retryable missing checkout error, got %v",
			err,
		)
	}

	if repo.activateCalled || repo.replaceCalled {
		t.Fatal("unbound invoice activated a subscription")
	}

	repo.checkoutSessionErr = nil

	repo.checkoutSession = &CheckoutSessionRecord{
		StripeSessionID:      "cs_123",
		UserID:               5,
		PlanID:               2,
		StripeCustomerID:     "cus_123",
		StripeSubscriptionID: "sub_123",
	}

	checkout := finalWebhookPayload(
		t,
		"evt_checkout_second",
		"checkout.session.completed",
		`{
            "id":"cs_123",
            "object":"checkout.session",
            "customer":"cus_123",
            "subscription":"sub_123",
            "metadata":{
                "user_id":"5",
                "plan_id":"2"
            }
        }`,
	)

	if err := deliver(checkout); err != nil {
		t.Fatalf("checkout completion failed: %v", err)
	}

	if !repo.replaceCalled {
		t.Fatal("checkout did not activate subscription")
	}

	repo.updateRenewalErr = nil
	repo.updateRenewalCalled = false

	if err := deliver(invoice); err != nil {
		t.Fatalf("invoice retry failed: %v", err)
	}

	if !repo.updateRenewalCalled {
		t.Fatal("invoice retry did not reconcile renewal")
	}

	if repo.activateCalled {
		t.Fatal("unexpected fallback activation")
	}

	t.Log("Invoice rejected before binding")
	t.Log("Checkout activation succeeded")
	t.Log("Invoice retry reconciled successfully")
}
