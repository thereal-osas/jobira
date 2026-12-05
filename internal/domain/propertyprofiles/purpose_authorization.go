package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
)

type propertyFamilyResolver interface {
	ResolvePropertyFamily(
		context.Context, uint, *uint,
	) (string, error)
}

func (r *SQLRepository) ResolvePropertyFamily(
	ctx context.Context,
	requesterID uint,
	companyID *uint,
) (string, error) {
	if ctx == nil || requesterID == 0 {
		return "", ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	var role, family, status string
	var err error

	if companyID == nil {
		err = r.db.QueryRowContext(ctx, `
            SELECT role,
                   COALESCE(account_family, ''),
                   account_status
            FROM users
            WHERE id = $1
        `, requesterID).Scan(&role, &family, &status)
	} else {
		if *companyID == 0 {
			return "", ErrInvalidInput
		}

		err = r.db.QueryRowContext(ctx, `
            SELECT u.role,
                   COALESCE(u.account_family, ''),
                   u.account_status
            FROM companies c
            JOIN users u ON u.id = c.owner_id
            WHERE c.id = $1
              AND c.owner_id = $2
              AND c.account_type = 'company'
        `, *companyID, requesterID).Scan(
			&role, &family, &status,
		)
	}

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrForbidden
	}

	if err != nil {
		return "", err
	}

	if !validPropertyIdentity(
		role, family, status, companyID != nil,
	) {
		return "", ErrForbidden
	}

	return family, nil
}

func validPropertyIdentity(
	role, family, status string,
	companyScoped bool,
) bool {
	if status != "active" {
		return false
	}

	if companyScoped {
		return role == "company" && family == "company"
	}

	switch family {
	case "household", "business_client":
		return role == "client"
	case "company":
		return role == "company"
	default:
		return false
	}
}

func (s *Service) authorizePropertyPurpose(
	ctx context.Context,
	requesterID uint,
	companyID *uint,
	purpose string,
	propertyType string,
) error {
	if ctx == nil || requesterID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	resolver, ok := s.repo.(propertyFamilyResolver)

	if !ok {
		return ErrForbidden
	}

	if !ValidPropertyPurpose(purpose, propertyType) {
		return ErrInvalidInput
	}

	family, err := resolver.ResolvePropertyFamily(
		ctx, requesterID, companyID,
	)

	if err != nil {
		return err
	}

	if !CanManagePropertyPurpose(
		family, purpose, propertyType,
	) {
		return ErrForbidden
	}

	return nil
}

func validatePropertyPurposeMutation(
	existing, requested string,
) error {
	if existing != "" &&
		requested != "" &&
		existing != requested {
		return ErrForbidden
	}

	return nil
}
