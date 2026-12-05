package billing

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCheckoutFamilyServiceEnforcement(t *testing.T) {
	databaseErr := errors.New("family lookup unavailable")

	cases := []struct {
		name             string
		authorizationErr error
		expectedErr      error
	}{
		{
			"incompatible_family",
			ErrIncompatibleSubscriptionFamily,
			ErrIncompatibleSubscriptionFamily,
		},
		{
			"database_failure",
			databaseErr,
			databaseErr,
		},
		{
			"authorized_reaches_email_lookup",
			nil,
			databaseErr,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockRepository{
				plan: &BillingPlan{
					ID:            100,
					StripePriceID: "price_fixture",
				},
				checkoutFamilyErr: tc.authorizationErr,
				emailErr:          databaseErr,
			}

			service := NewService(
				repo,
				checkoutConfig(),
				nil,
				nil,
			)

			session, err := service.CreateCheckoutSession(
				context.Background(),
				42,
				CreateCheckoutSessionRequest{
					PlanID: 100,
				},
			)

			if session != nil {
				t.Fatal("unexpected checkout session")
			}

			if !errors.Is(err, tc.expectedErr) {
				t.Fatalf("unexpected error: %v", err)
			}

			if repo.checkoutFamilyCalls != 1 {
				t.Fatalf(
					"expected one authorization call, got %d",
					repo.checkoutFamilyCalls,
				)
			}

			if repo.checkoutFamilyUserID != 42 ||
				repo.checkoutFamilyPlanID != 100 {
				t.Fatal("incorrect authorization identifiers")
			}
		})
	}
}

func TestCheckoutFamilyHTTPEnforcement(t *testing.T) {
	cases := []struct {
		name             string
		authorizationErr error
		expectedStatus   int
	}{
		{
			"incompatible_family",
			ErrIncompatibleSubscriptionFamily,
			http.StatusForbidden,
		},
		{
			"database_failure",
			errors.New("database unavailable"),
			http.StatusInternalServerError,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := &MockRepository{
				plan: &BillingPlan{
					ID:            100,
					StripePriceID: "price_fixture",
				},
				checkoutFamilyErr: tc.authorizationErr,
			}

			router := newBillingTestRouter(
				repo,
				42,
				"client",
				checkoutConfig(),
			)

			req := httptest.NewRequest(
				http.MethodPost,
				"/billing/checkout",
				strings.NewReader(`{"plan_id":100}`),
			)

			res := httptest.NewRecorder()

			router.ServeHTTP(res, req)

			if res.Code != tc.expectedStatus {
				t.Fatalf(
					"expected status %d, got %d: %s",
					tc.expectedStatus,
					res.Code,
					res.Body.String(),
				)
			}

			if repo.checkoutFamilyCalls != 1 {
				t.Fatal("checkout authorization was not enforced")
			}

			if repo.checkoutFamilyUserID != 42 ||
				repo.checkoutFamilyPlanID != 100 {
				t.Fatal("incorrect authorization identifiers")
			}
		})
	}
}

func TestCheckoutFamilyMissingAuthorizerFailsClosed(t *testing.T) {
	repo := struct {
		Repository
	}{
		Repository: &MockRepository{},
	}

	err := authorizeCheckoutAccount(
		context.Background(),
		repo,
		42,
		100,
	)

	if !errors.Is(err, ErrIncompatibleSubscriptionFamily) {
		t.Fatalf("missing authorizer did not fail closed: %v", err)
	}
}
