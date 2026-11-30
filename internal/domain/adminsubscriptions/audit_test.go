package adminsubscriptions

import (
	"context"
	"errors"
	"testing"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func TestRequireAuditAdmin(t *testing.T) {
	tests := []struct {
		name       string
		ctx        context.Context
		expectedID uint
		allowed    bool
	}{
		{
			name: "authenticated administrator",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					UserID: 99,
					Role:   "admin",
				},
			),
			expectedID: 99,
			allowed:    true,
		},
		{
			name: "missing identity",
			ctx:  context.Background(),
		},
		{
			name: "cleaner denied",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					UserID: 12,
					Role:   "cleaner",
				},
			),
		},
		{
			name: "client denied",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					UserID: 15,
					Role:   "client",
				},
			),
		},
		{
			name: "administrator with zero ID denied",
			ctx: identity.WithUser(
				context.Background(),
				identity.UserIdentity{
					Role: "admin",
				},
			),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			id, err := requireAuditAdmin(tt.ctx)

			if tt.allowed {
				if err != nil || id != tt.expectedID {
					t.Fatalf("expected admin %d, got %d, error %v",
						tt.expectedID, id, err)
				}
				return
			}

			if !errors.Is(err, ErrAdminIdentityRequired) {
				t.Fatalf("expected administrator identity error, got %v", err)
			}

			if id != 0 {
				t.Fatalf("expected zero administrator ID, got %d", id)
			}
		})
	}
}

func TestSubscriptionPlanAuditState(t *testing.T) {
	plan := &AdminSubscriptionPlan{
		Name:             "Premium",
		RoleType:         "cleaner",
		PricePence:       2499,
		BillingInterval:  "monthly",
		ApplicationLimit: 100,
		JobPostLimit:     0,
		CleanerSeatLimit: 1,
		IsActive:         true,
	}

	state := subscriptionPlanAuditState(plan)

	expected := map[string]string{
		"name":               "Premium",
		"role_type":          "cleaner",
		"price_pence":        "2499",
		"billing_interval":   "monthly",
		"application_limit":  "100",
		"job_post_limit":     "0",
		"cleaner_seat_limit": "1",
		"is_active":          "true",
	}

	if len(state) != len(expected) {
		t.Fatalf("unexpected audit state size: %d", len(state))
	}

	for key, value := range expected {
		if state[key] != value {
			t.Errorf("%s: expected %q, got %q", key, value, state[key])
		}
	}
}
