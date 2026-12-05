package auth

import (
	"context"
	"errors"
	"testing"
)

func TestLiveLegacyHistoricalSubscriptionEvidence(t *testing.T) {
	repo := newLiveIdentityRepository(t)

	for _, status := range []string{
		"cancelled",
		"expired",
		"unpaid",
		"paused",
	} {
		t.Run(status, func(t *testing.T) {
			ctx := context.Background()

			user := createLiveIdentityUser(
				t, repo, "user", "",
			)

			_, err := repo.db.ExecContext(ctx, `
                INSERT INTO user_subscriptions (
                    user_id, status
                )
                VALUES ($1, $2)
            `, user.ID, status)

			if err != nil {
				t.Fatal(err)
			}

			err = repo.SelectLegacyAccountFamily(
				ctx, user.ID, "cleaner", "solo",
			)

			if !errors.Is(err, ErrAccountFamilyConflict) {
				t.Fatalf(
					"expected historical evidence conflict, got %v",
					err,
				)
			}

			saved, err := repo.GetUserByEmail(
				ctx, user.Email,
			)

			if err != nil {
				t.Fatal(err)
			}

			if saved.Role != "user" ||
				saved.AccountFamily != "" {
				t.Fatal("historical account identity changed")
			}

			var savedStatus string

			err = repo.db.QueryRowContext(ctx, `
                SELECT status
                FROM user_subscriptions
                WHERE user_id = $1
            `, user.ID).Scan(&savedStatus)

			if err != nil {
				t.Fatal(err)
			}

			if savedStatus != status {
				t.Fatal("historical subscription changed")
			}
		})
	}
}
