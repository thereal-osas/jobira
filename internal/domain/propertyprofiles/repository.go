package propertyprofiles

import "context"

type Repository interface {
	Create(ctx context.Context, property *Property) error

	GetByID(ctx context.Context, propertyID uint) (*Property, error)
	GetAccessibleByID(ctx context.Context, requesterID uint, propertyID uint) (*Property, error)

	ListByOwner(ctx context.Context, ownerUserID uint) ([]Property, error)

	ListByCompany(ctx context.Context, companyID uint) ([]Property, error)
	ListAccessibleByCompany(ctx context.Context, requesterID uint, companyID uint) ([]Property, error)

	Update(ctx context.Context, requesterID uint, property *Property) error

	Archive(ctx context.Context, requesterID uint, propertyID uint) error

	GetCompanyOwnerID(ctx context.Context, companyID uint) (uint, error)
}
