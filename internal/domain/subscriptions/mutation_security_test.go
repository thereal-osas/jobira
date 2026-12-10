package subscriptions

import (
	"context"
	"errors"
	"testing"
)

func assertStatusMutationBlocked(
	t *testing.T,
	userID uint,
	status string,
	expected error,
) {
	t.Helper()

	repo := &MockRepository{}
	service := NewService(repo)

	err := service.UpdateStatus(
		context.Background(),
		userID,
		UpdateSubscriptionStatusRequest{
			Status: status,
		},
	)

	if !errors.Is(err, expected) {
		t.Fatalf(
			"status %q: expected %v, got %v",
			status, expected, err,
		)
	}

	if repo.lastUpdateUserID != 0 ||
		repo.lastUpdateStatus != "" {
		t.Fatal("unauthorised repository mutation")
	}
}

func TestMutationSecurityPaidActivation(t *testing.T) {
	for _, status := range []string{
		"active",
		" active ",
		"\tactive\n",
	} {
		t.Run(status, func(t *testing.T) {
			assertStatusMutationBlocked(
				t, 10, status,
				ErrBillingManagedSubscription,
			)
		})
	}
}

func TestMutationSecurityTrialActivation(t *testing.T) {
	for _, status := range []string{
		"trial",
		" trial ",
		"\ttrial\n",
	} {
		t.Run(status, func(t *testing.T) {
			assertStatusMutationBlocked(
				t, 10, status,
				ErrBillingManagedSubscription,
			)
		})
	}
}

func TestMutationSecurityLifecycle(t *testing.T) {
	for _, status := range []string{
		"cancelled",
		"expired",
		"past_due",
	} {
		t.Run(status, func(t *testing.T) {
			assertStatusMutationBlocked(
				t, 10, status,
				ErrBillingManagedSubscription,
			)
		})
	}
}

func TestMutationSecurityInvalidInput(t *testing.T) {
	t.Run("zero user", func(t *testing.T) {
		assertStatusMutationBlocked(
			t, 0, "active", ErrInvalidInput,
		)
	})

	t.Run("empty status", func(t *testing.T) {
		assertStatusMutationBlocked(
			t, 10, "", ErrInvalidInput,
		)
	})

	t.Run("unknown status", func(t *testing.T) {
		assertStatusMutationBlocked(
			t, 10, "premium", ErrInvalidStatus,
		)
	})
}
