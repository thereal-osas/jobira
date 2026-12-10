package referrals

import (
	"testing"
	"time"
)

func TestCommercialPaymentAuthorization(t *testing.T) {
	now := time.Date(
		2027, 7, 1, 12, 0, 0, 0, time.UTC,
	)

	valid := func() CommercialAuthorizationRequest {
		return CommercialAuthorizationRequest{
			UserID:          10,
			PlanID:          20,
			RequestID:       "referral-request-001",
			Kind:            "checkout",
			CustomerID:      "cus_Test",
			PriceID:         "price_Test",
			ProductID:       "prod_Test",
			BaseAmountPence: 899,
			ExpiresAt:       now.Add(time.Hour),
		}
	}

	stored := func(
		request CommercialAuthorizationRequest,
	) *CommercialPaymentAuthorization {
		discount, payable, _ :=
			commercialAuthorizationAmounts(
				request.BaseAmountPence,
			)

		return &CommercialPaymentAuthorization{
			RequestID:           request.RequestID,
			RewardID:            100,
			UserID:              request.UserID,
			PlanID:              request.PlanID,
			Kind:                request.Kind,
			CustomerID:          request.CustomerID,
			PriceID:             request.PriceID,
			ProductID:           request.ProductID,
			SubscriptionID:      request.SubscriptionID,
			InvoiceID:           request.InvoiceID,
			BaseAmountPence:     request.BaseAmountPence,
			DiscountAmountPence: discount,
			PayableAmountPence:  payable,
			AuthorizedAt:        now,
			ExpiresAt:           request.ExpiresAt,
			Status:              "reserved",
		}
	}

	reject := func(
		t *testing.T,
		request CommercialAuthorizationRequest,
	) {
		t.Helper()

		if validateCommercialAuthorizationRequest(
			request, now,
		) == nil {
			t.Fatal("invalid authorization accepted")
		}
	}

	t.Run("01_valid_checkout", func(t *testing.T) {
		if err := validateCommercialAuthorizationRequest(
			valid(), now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("02_valid_renewal", func(t *testing.T) {
		request := valid()
		request.Kind = "renewal"
		request.SubscriptionID = "sub_Test"
		request.InvoiceID = "in_Test"

		if err := validateCommercialAuthorizationRequest(
			request, now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("03_account_and_request_identity", func(t *testing.T) {
		request := valid()
		request.UserID = 0
		reject(t, request)

		request = valid()
		request.PlanID = 0
		reject(t, request)

		request = valid()
		request.RequestID = ""
		reject(t, request)

		request = valid()
		request.RequestID = "invalid request"
		reject(t, request)
	})

	t.Run("04_stripe_identity", func(t *testing.T) {
		request := valid()
		request.CustomerID = "sub_Test"
		reject(t, request)

		request = valid()
		request.PriceID = "price_"
		reject(t, request)

		request = valid()
		request.ProductID = "cus_Test"
		reject(t, request)
	})

	t.Run("05_checkout_and_renewal_separation", func(t *testing.T) {
		request := valid()
		request.SubscriptionID = "sub_Test"
		reject(t, request)

		request = valid()
		request.InvoiceID = "in_Test"
		reject(t, request)

		request = valid()
		request.Kind = "renewal"
		reject(t, request)

		request = valid()
		request.Kind = "unsupported"
		reject(t, request)
	})

	t.Run("06_authorization_expiry", func(t *testing.T) {
		request := valid()
		request.ExpiresAt = now
		reject(t, request)

		request.ExpiresAt = now.Add(-time.Second)
		reject(t, request)

		request.ExpiresAt =
			now.Add(24*time.Hour + time.Second)
		reject(t, request)

		request.ExpiresAt = now.Add(24 * time.Hour)

		if err := validateCommercialAuthorizationRequest(
			request, now,
		); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("07_approved_price_arithmetic", func(t *testing.T) {
		cases := []struct {
			base, discount, payable int64
		}{
			{899, 180, 719},
			{1199, 240, 959},
			{1499, 300, 1199},
			{2000, 400, 1600},
			{2499, 500, 1999},
			{2500, 500, 2000},
			{2999, 600, 2399},
		}

		for _, entry := range cases {
			discount, payable, err :=
				commercialAuthorizationAmounts(entry.base)

			if err != nil ||
				discount != entry.discount ||
				payable != entry.payable {
				t.Fatalf(
					"base=%d discount=%d payable=%d error=%v",
					entry.base, discount, payable, err,
				)
			}
		}
	})

	t.Run("08_invalid_financial_amounts", func(t *testing.T) {
		for _, base := range []int64{
			-1, 0, 1, 2, 2147483648,
		} {
			if _, _, err :=
				commercialAuthorizationAmounts(base); err == nil {
				t.Fatalf("invalid amount accepted: %d", base)
			}
		}
	})

	t.Run("09_exact_request_replay_binding", func(t *testing.T) {
		request := valid()

		if err := verifyCommercialAuthorizationBinding(
			stored(request), request,
		); err != nil {
			t.Fatal(err)
		}

		mutations := []func(*CommercialPaymentAuthorization){
			func(a *CommercialPaymentAuthorization) {
				a.UserID++
			},
			func(a *CommercialPaymentAuthorization) {
				a.PlanID++
			},
			func(a *CommercialPaymentAuthorization) {
				a.RewardID = 0
			},
			func(a *CommercialPaymentAuthorization) {
				a.CustomerID = "cus_Other"
			},
			func(a *CommercialPaymentAuthorization) {
				a.PriceID = "price_Other"
			},
			func(a *CommercialPaymentAuthorization) {
				a.ProductID = "prod_Other"
			},
			func(a *CommercialPaymentAuthorization) {
				a.DiscountAmountPence++
			},
			func(a *CommercialPaymentAuthorization) {
				a.PayableAmountPence--
			},
			func(a *CommercialPaymentAuthorization) {
				a.ExpiresAt = a.ExpiresAt.Add(time.Second)
			},
		}

		for i, mutate := range mutations {
			authorization := stored(request)
			mutate(authorization)

			if verifyCommercialAuthorizationBinding(
				authorization, request,
			) == nil {
				t.Fatalf("mutation %d accepted", i)
			}
		}
	})

	t.Run("10_terminal_and_renewal_replay_protection", func(t *testing.T) {
		request := valid()

		for _, status := range []string{
			"paid", "expired", "failed", "unknown",
		} {
			authorization := stored(request)
			authorization.Status = status

			if verifyCommercialAuthorizationBinding(
				authorization, request,
			) == nil {
				t.Fatalf("terminal state accepted: %s", status)
			}
		}

		request.Kind = "renewal"
		request.SubscriptionID = "sub_Test"
		request.InvoiceID = "in_Test"

		authorization := stored(request)
		authorization.InvoiceID = "in_Other"

		if verifyCommercialAuthorizationBinding(
			authorization, request,
		) == nil {
			t.Fatal("different renewal invoice accepted")
		}

		authorization = stored(request)
		authorization.SubscriptionID = "sub_Other"

		if verifyCommercialAuthorizationBinding(
			authorization, request,
		) == nil {
			t.Fatal("different subscription accepted")
		}
	})
}
