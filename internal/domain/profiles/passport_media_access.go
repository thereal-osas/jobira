package profiles

import (
	"context"

	"github.com/rodrigueghenda/jobira/internal/domain/subscriptionaccess"
)

var _ PassportMediaTierResolver = subscriptionaccess.PassportMediaAccessResolver{}

func (r *PassportRepository) AttachEntitledPortfolioMedia(
	ctx context.Context,
	ownerID, projectID uint,
	metadata PassportVerifiedMedia,
	aiUsage string,
) error {
	return r.AttachVerifiedPortfolioMedia(
		ctx,
		ownerID,
		projectID,
		metadata,
		aiUsage,
		subscriptionaccess.PassportMediaAccessResolver{},
	)
}
