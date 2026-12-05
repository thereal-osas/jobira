package propertyprofiles

import (
	"context"
	"errors"
)

type Service struct {
	repo Repository
}

func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

func (s *Service) Create(
	ctx context.Context,
	requesterID uint,
	req CreatePropertyRequest,
) (*Property, error) {
	if requesterID == 0 {
		return nil, ErrForbidden
	}

	req.Normalize()

	if !req.Validate() {
		return nil, ErrInvalidInput
	}

	if req.CompanyID != nil {
		ownerID, err := s.repo.GetCompanyOwnerID(ctx, *req.CompanyID)
		if err != nil {
			return nil, err
		}

		if ownerID != requesterID {
			return nil, ErrForbidden
		}
	}

	if err := s.authorizePropertyPurpose(
		ctx,
		requesterID,
		req.CompanyID,
		req.PropertyPurpose,
		req.PropertyType,
	); err != nil {
		return nil, err
	}

	property := &Property{
		OwnerUserID:          requesterID,
		CompanyID:            req.CompanyID,
		Name:                 req.Name,
		PropertyType:         req.PropertyType,
		PropertyPurpose:      req.PropertyPurpose,
		AddressLine1:         req.AddressLine1,
		AddressLine2:         req.AddressLine2,
		City:                 req.City,
		Postcode:             req.Postcode,
		Bedrooms:             req.Bedrooms,
		Bathrooms:            req.Bathrooms,
		AccessInstructions:   req.AccessInstructions,
		CleaningInstructions: req.CleaningInstructions,
	}

	if err := s.repo.Create(ctx, property); err != nil {
		return nil, err
	}

	return property, nil
}

func (s *Service) GetByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*Property, error) {
	if requesterID == 0 || propertyID == 0 {
		return nil, ErrInvalidInput
	}

	property, err := s.repo.GetAccessibleByID(
		ctx,
		requesterID,
		propertyID,
	)
	if err != nil {
		return nil, err
	}

	if !property.IsActive {
		return nil, ErrPropertyInactive
	}

	return property, nil
}
func (s *Service) ListMine(
	ctx context.Context,
	requesterID uint,
) ([]Property, error) {
	if requesterID == 0 {
		return nil, ErrForbidden
	}

	return s.repo.ListByOwner(ctx, requesterID)
}

func (s *Service) ListCompany(
	ctx context.Context,
	requesterID uint,
	companyID uint,
) ([]Property, error) {
	if requesterID == 0 || companyID == 0 {
		return nil, ErrInvalidInput
	}

	ownerID, err := s.repo.GetCompanyOwnerID(ctx, companyID)
	if errors.Is(err, ErrCompanyNotFound) {
		return nil, ErrPropertyNotFound
	}
	if err != nil {
		return nil, err
	}

	if ownerID != requesterID {
		return nil, ErrPropertyNotFound
	}

	return s.repo.ListAccessibleByCompany(ctx, requesterID, companyID)
}
func (s *Service) Update(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
	req UpdatePropertyRequest,
) (*Property, error) {
	if requesterID == 0 || propertyID == 0 {
		return nil, ErrInvalidInput
	}

	property, err := s.GetByID(ctx, requesterID, propertyID)
	if err != nil {
		return nil, err
	}

	// Ownership cannot be changed through a normal update.
	req.CompanyID = property.CompanyID
	req.Normalize()
	if req.PropertyPurpose == "" {
		req.PropertyPurpose = property.PropertyPurpose
	}

	if !req.Validate() {
		return nil, ErrInvalidInput
	}

	if err := validatePropertyPurposeMutation(
		property.PropertyPurpose,
		req.PropertyPurpose,
	); err != nil {
		return nil, err
	}

	if err := s.authorizePropertyPurpose(
		ctx,
		requesterID,
		property.CompanyID,
		req.PropertyPurpose,
		req.PropertyType,
	); err != nil {
		return nil, err
	}

	property.Name = req.Name
	property.PropertyType = req.PropertyType
	property.PropertyPurpose = req.PropertyPurpose
	property.AddressLine1 = req.AddressLine1
	property.AddressLine2 = req.AddressLine2
	property.City = req.City
	property.Postcode = req.Postcode
	property.Bedrooms = req.Bedrooms
	property.Bathrooms = req.Bathrooms
	property.AccessInstructions = req.AccessInstructions
	property.CleaningInstructions = req.CleaningInstructions

	if err := s.repo.Update(ctx, requesterID, property); err != nil {
		return nil, err
	}

	return s.GetByID(ctx, requesterID, propertyID)
}

func (s *Service) Archive(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) error {
	if requesterID == 0 || propertyID == 0 {
		return ErrInvalidInput
	}

	if _, err := s.GetByID(ctx, requesterID, propertyID); err != nil {
		return err
	}

	return s.repo.Archive(ctx, requesterID, propertyID)
}
