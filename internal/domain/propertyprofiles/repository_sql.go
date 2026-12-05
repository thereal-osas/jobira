package propertyprofiles

import (
	"context"
	"database/sql"
	"errors"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) Create(
	ctx context.Context,
	property *Property,
) error {
	if property == nil || property.OwnerUserID == 0 {
		return ErrInvalidInput
	}

	query := `
        INSERT INTO property_profiles (
            owner_user_id,
            company_id,
            name,
            property_type,
            address_line_1,
            address_line_2,
            city,
            postcode,
            bedrooms,
            bathrooms,
            access_instructions,
            cleaning_instructions, property_purpose
        )
        VALUES (
            $1, $2, $3, $4, $5, $6,
            $7, $8, $9, $10, $11, $12, NULLIF($13, '')
        )
        RETURNING id, is_active, created_at, updated_at
    `

	args := []interface{}{
		property.OwnerUserID,
		property.CompanyID,
		property.Name,
		property.PropertyType,
		property.AddressLine1,
		property.AddressLine2,
		property.City,
		property.Postcode,
		property.Bedrooms,
		property.Bathrooms,
		property.AccessInstructions,
		property.CleaningInstructions,
		property.PropertyPurpose,
	}

	if property.CompanyID == nil {
		tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
			Isolation: sql.LevelReadCommitted,
		})

		if err != nil {
			return err
		}

		defer tx.Rollback()

		if err := enforceTransactionalPropertyCapacity(
			ctx, tx, property,
		); err != nil {
			return err
		}

		if err := tx.QueryRowContext(
			ctx, query, args...,
		).Scan(
			&property.ID,
			&property.IsActive,
			&property.CreatedAt,
			&property.UpdatedAt,
		); err != nil {
			return err
		}

		return tx.Commit()
	}

	if *property.CompanyID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	if err := lockCompanyOwner(
		ctx,
		tx,
		*property.CompanyID,
		property.OwnerUserID,
	); err != nil {
		return err
	}

	if err := tx.QueryRowContext(ctx, query, args...).Scan(
		&property.ID,
		&property.IsActive,
		&property.CreatedAt,
		&property.UpdatedAt,
	); err != nil {
		return err
	}

	return tx.Commit()
}
func (r *SQLRepository) GetByID(
	ctx context.Context,
	propertyID uint,
) (*Property, error) {
	query := `
        SELECT
            id,
            owner_user_id,
            company_id,
            name,
            property_type, COALESCE(property_purpose, ''),
            address_line_1,
            address_line_2,
            city,
            postcode,
            bedrooms,
            bathrooms,
            access_instructions,
            cleaning_instructions,
            is_active,
            created_at,
            updated_at
        FROM property_profiles
        WHERE id = $1
    `

	property := &Property{}

	err := r.db.QueryRowContext(
		ctx,
		query,
		propertyID,
	).Scan(
		&property.ID,
		&property.OwnerUserID,
		&property.CompanyID,
		&property.Name,
		&property.PropertyType,
		&property.PropertyPurpose,
		&property.AddressLine1,
		&property.AddressLine2,
		&property.City,
		&property.Postcode,
		&property.Bedrooms,
		&property.Bathrooms,
		&property.AccessInstructions,
		&property.CleaningInstructions,
		&property.IsActive,
		&property.CreatedAt,
		&property.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPropertyNotFound
	}

	if err != nil {
		return nil, err
	}

	return property, nil
}
func (r *SQLRepository) ListByOwner(
	ctx context.Context,
	ownerUserID uint,
) ([]Property, error) {
	return r.list(ctx, `
        SELECT
            id, owner_user_id, company_id, name, property_type, COALESCE(property_purpose, ''),
            address_line_1, address_line_2, city, postcode,
            bedrooms, bathrooms, access_instructions,
            cleaning_instructions, is_active, created_at, updated_at
        FROM property_profiles
        WHERE owner_user_id = $1
          AND company_id IS NULL
          AND is_active = TRUE
        ORDER BY created_at DESC, id DESC
    `, ownerUserID)
}

func (r *SQLRepository) ListAccessibleByCompany(
	ctx context.Context,
	requesterID uint,
	companyID uint,
) ([]Property, error) {
	if requesterID == 0 || companyID == 0 {
		return nil, ErrInvalidInput
	}

	return r.list(ctx, `
        SELECT
            p.id,
            p.owner_user_id,
            p.company_id,
            p.name,
            p.property_type, COALESCE(p.property_purpose, ''),
            p.address_line_1,
            p.address_line_2,
            p.city,
            p.postcode,
            p.bedrooms,
            p.bathrooms,
            p.access_instructions,
            p.cleaning_instructions,
            p.is_active,
            p.created_at,
            p.updated_at
        FROM property_profiles p
        JOIN companies c
          ON c.id = p.company_id
        WHERE p.company_id = $1
          AND c.owner_id = $2
          AND p.is_active = TRUE
        ORDER BY p.created_at DESC, p.id DESC
    `, companyID, requesterID)
}
func (r *SQLRepository) ListByCompany(
	ctx context.Context,
	companyID uint,
) ([]Property, error) {
	return r.list(ctx, `
        SELECT
            id, owner_user_id, company_id, name, property_type, COALESCE(property_purpose, ''),
            address_line_1, address_line_2, city, postcode,
            bedrooms, bathrooms, access_instructions,
            cleaning_instructions, is_active, created_at, updated_at
        FROM property_profiles
        WHERE company_id = $1
          AND is_active = TRUE
        ORDER BY created_at DESC, id DESC
    `, companyID)
}

func (r *SQLRepository) list(
	ctx context.Context,
	query string,
	args ...interface{},
) ([]Property, error) {
	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	properties := make([]Property, 0)

	for rows.Next() {
		var property Property

		err := rows.Scan(
			&property.ID,
			&property.OwnerUserID,
			&property.CompanyID,
			&property.Name,
			&property.PropertyType,
			&property.PropertyPurpose,
			&property.AddressLine1,
			&property.AddressLine2,
			&property.City,
			&property.Postcode,
			&property.Bedrooms,
			&property.Bathrooms,
			&property.AccessInstructions,
			&property.CleaningInstructions,
			&property.IsActive,
			&property.CreatedAt,
			&property.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		properties = append(properties, property)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return properties, nil
}
func (r *SQLRepository) Update(
	ctx context.Context,
	requesterID uint,
	property *Property,
) error {
	if requesterID == 0 || property == nil || property.ID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var companyID sql.NullInt64

	err = tx.QueryRowContext(ctx, `
        SELECT company_id
        FROM property_profiles
        WHERE id = $1 AND is_active = TRUE
    `, property.ID).Scan(&companyID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPropertyNotFound
	}
	if err != nil {
		return err
	}

	if companyID.Valid {
		if companyID.Int64 <= 0 {
			return ErrPropertyNotFound
		}

		if err := lockCompanyOwner(
			ctx, tx, uint(companyID.Int64), requesterID,
		); err != nil {
			if errors.Is(err, ErrForbidden) ||
				errors.Is(err, ErrCompanyNotFound) {
				return ErrPropertyNotFound
			}
			return err
		}
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE property_profiles AS p
        SET name = $3,
            property_type = $4,
            address_line_1 = $5,
            address_line_2 = $6,
            city = $7,
            postcode = $8,
            bedrooms = $9,
            bathrooms = $10,
            access_instructions = $11,
            cleaning_instructions = $12,
            property_purpose = COALESCE(NULLIF($13, ''), property_purpose),
            updated_at = NOW()
        WHERE p.id = $1
          AND p.is_active = TRUE
          AND (
              (p.company_id IS NULL AND p.owner_user_id = $2)
              OR EXISTS (
                  SELECT 1
                  FROM companies c
                  WHERE c.id = p.company_id
                    AND c.owner_id = $2
              )
          )
    `,
		property.ID,
		requesterID,
		property.Name,
		property.PropertyType,
		property.AddressLine1,
		property.AddressLine2,
		property.City,
		property.Postcode,
		property.Bedrooms,
		property.Bathrooms,
		property.AccessInstructions,
		property.CleaningInstructions,
		property.PropertyPurpose,
	)
	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if affected == 0 {
		return ErrPropertyNotFound
	}

	return tx.Commit()
}
func (r *SQLRepository) Archive(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) error {
	if requesterID == 0 || propertyID == 0 {
		return ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var companyID sql.NullInt64

	err = tx.QueryRowContext(ctx, `
        SELECT company_id
        FROM property_profiles
        WHERE id = $1
          AND is_active = TRUE
    `, propertyID).Scan(&companyID)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrPropertyNotFound
	}
	if err != nil {
		return err
	}

	if companyID.Valid {
		if companyID.Int64 <= 0 {
			return ErrPropertyNotFound
		}

		if err := lockCompanyOwner(
			ctx,
			tx,
			uint(companyID.Int64),
			requesterID,
		); err != nil {
			if errors.Is(err, ErrForbidden) ||
				errors.Is(err, ErrCompanyNotFound) {
				return ErrPropertyNotFound
			}
			return err
		}
	}

	result, err := tx.ExecContext(ctx, `
        UPDATE property_profiles AS p
        SET is_active = FALSE,
            updated_at = NOW()
        WHERE p.id = $1
          AND p.is_active = TRUE
          AND (
              (
                  p.company_id IS NULL
                  AND p.owner_user_id = $2
              )
              OR EXISTS (
                  SELECT 1
                  FROM companies c
                  WHERE c.id = p.company_id
                    AND c.owner_id = $2
              )
          )
    `, propertyID, requesterID)

	if err != nil {
		return err
	}

	affected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if affected == 0 {
		return ErrPropertyNotFound
	}

	return tx.Commit()
}
func (r *SQLRepository) GetCompanyOwnerID(
	ctx context.Context,
	companyID uint,
) (uint, error) {
	var ownerID uint

	err := r.db.QueryRowContext(ctx, `
        SELECT owner_id
        FROM companies
        WHERE id = $1
    `, companyID).Scan(&ownerID)

	if errors.Is(err, sql.ErrNoRows) {
		return 0, ErrCompanyNotFound
	}
	if err != nil {
		return 0, err
	}

	return ownerID, nil
}

func (r *SQLRepository) GetAccessibleByID(
	ctx context.Context,
	requesterID uint,
	propertyID uint,
) (*Property, error) {
	if requesterID == 0 || propertyID == 0 {
		return nil, ErrInvalidInput
	}

	property := &Property{}

	err := r.db.QueryRowContext(ctx, `
        SELECT
            p.id,
            p.owner_user_id,
            p.company_id,
            p.name,
            p.property_type, COALESCE(p.property_purpose, ''),
            p.address_line_1,
            p.address_line_2,
            p.city,
            p.postcode,
            p.bedrooms,
            p.bathrooms,
            p.access_instructions,
            p.cleaning_instructions,
            p.is_active,
            p.created_at,
            p.updated_at
        FROM property_profiles p
        WHERE p.id = $1
          AND (
              (
                  p.company_id IS NULL
                  AND p.owner_user_id = $2
              )
              OR EXISTS (
                  SELECT 1
                  FROM companies c
                  WHERE c.id = p.company_id
                    AND c.owner_id = $2
              )
          )
    `, propertyID, requesterID).Scan(
		&property.ID,
		&property.OwnerUserID,
		&property.CompanyID,
		&property.Name,
		&property.PropertyType,
		&property.PropertyPurpose,
		&property.AddressLine1,
		&property.AddressLine2,
		&property.City,
		&property.Postcode,
		&property.Bedrooms,
		&property.Bathrooms,
		&property.AccessInstructions,
		&property.CleaningInstructions,
		&property.IsActive,
		&property.CreatedAt,
		&property.UpdatedAt,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrPropertyNotFound
	}

	if err != nil {
		return nil, err
	}

	return property, nil
}
