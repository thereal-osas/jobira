package reputation

import (
	"context"
	"errors"
	"testing"
)

func TestLifetimeDirectReferralGuard(t *testing.T) {
	repo := NewSQLRepository(nil)

	for _, actor := range []XPActorType{
		XPActorCleaner,
		XPActorCompany,
	} {
		t.Run(string(actor), func(t *testing.T) {
			awarded, err := repo.AwardXP(
				context.Background(),
				actor,
				1,
				XPPaidReferral,
				"lifetime:successful_paid_referral:1",
			)

			if awarded || !errors.Is(err, ErrInvalidXPEvent) {
				t.Fatal("Direct referral award must be rejected")
			}
		})
	}
}
