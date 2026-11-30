package billing

import (
	"errors"
	"testing"
)

func TestPlanChangeSecurityValidQuantity(t *testing.T) {
	repo := newCancellationIntegrationRepository()
	subscription := cancellationSecurityFixture()

	err := runCancellationIntegrationWebhook(
		t, repo, subscription,
	)

	if err != nil {
		t.Fatal(err)
	}

	if !repo.reconciled {
		t.Fatal("valid subscription was not reconciled")
	}
}

func TestPlanChangeSecurityInvalidQuantity(t *testing.T) {
	for _, quantity := range []int64{0, -1, 2, 100} {
		repo := newCancellationIntegrationRepository()
		subscription := cancellationSecurityFixture()

		subscription.Items.Data[0].Quantity = quantity

		err := runCancellationIntegrationWebhook(
			t, repo, subscription,
		)

		if !errors.Is(err, ErrSubscriptionPriceMismatch) {
			t.Fatalf(
				"quantity %d: expected price mismatch, got %v",
				quantity,
				err,
			)
		}

		if repo.reconciled {
			t.Fatalf(
				"invalid quantity %d was reconciled",
				quantity,
			)
		}
	}
}

func TestPlanChangeSecurityMismatchedPrice(t *testing.T) {
	repo := newCancellationIntegrationRepository()
	subscription := cancellationSecurityFixture()

	subscription.Items.Data[0].Price.ID =
		"price_unexpected_plan"

	err := runCancellationIntegrationWebhook(
		t, repo, subscription,
	)

	if !errors.Is(err, ErrSubscriptionPriceMismatch) {
		t.Fatalf("expected price mismatch, got %v", err)
	}

	if repo.reconciled {
		t.Fatal("mismatched price was reconciled")
	}
}

func TestPlanChangeSecurityMultipleItems(t *testing.T) {
	repo := newCancellationIntegrationRepository()
	subscription := cancellationSecurityFixture()

	subscription.Items.Data = append(
		subscription.Items.Data,
		subscription.Items.Data[0],
	)

	err := runCancellationIntegrationWebhook(
		t, repo, subscription,
	)

	if err == nil {
		t.Fatal("multiple subscription items accepted")
	}

	if repo.reconciled {
		t.Fatal("invalid subscription was reconciled")
	}
}
