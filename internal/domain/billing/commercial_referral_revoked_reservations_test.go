package billing

import (
	"context"
	"testing"
)

func TestCommercialRevokedReservationReleaseGate(t *testing.T) {
	ctx := context.Background()

	t.Run("repository_gate_closed", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("requires closed release gate")
		}

		repository := &SQLRepository{}

		rows, err :=
			repository.ListExpiredRevokedCommercialReservations(ctx)

		if err != errCommercialReferralBillingNotReady {
			t.Fatalf("unexpected error: %v", err)
		}

		if len(rows) != 0 {
			t.Fatal("closed gate returned reservations")
		}
	})

	t.Run("service_gate_closed", func(t *testing.T) {
		if commercialReferralBillingReleased {
			t.Skip("requires closed release gate")
		}

		service := &Service{}

		if err := service.reconcileRevokedCommercialReservations(
			ctx,
		); err != nil {
			t.Fatal(err)
		}
	})
}
