package adminsubscriptions

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
)

func subscriptionAuditTestContext() context.Context {
	return identity.WithUser(
		context.Background(),
		identity.UserIdentity{
			UserID: 99,
			Role:   "admin",
		},
	)
}
