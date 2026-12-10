package jobs

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func authorizePaidPublicationPurpose(
	ctx context.Context,
	tx *sql.Tx,
	job *Job,
) error {
	if ctx == nil || tx == nil || job == nil ||
		job.ID == 0 || job.ClientID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	var purpose string

	err := tx.QueryRowContext(ctx, `
        SELECT COALESCE(job_purpose, '')
        FROM jobs
        WHERE id = $1
    `, job.ID).Scan(&purpose)

	if err != nil {
		return err
	}

	job.JobPurpose = purpose

	if purpose == "" {
		return ErrForbidden
	}

	return authorizeTransactionalJobPurpose(ctx, tx, job, purpose)
}

func authorizeTransactionalJobPurpose(
	ctx context.Context,
	tx *sql.Tx,
	job *Job,
	purpose string,
) error {
	if ctx == nil || tx == nil || job == nil || job.ClientID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if purpose == "" {
		return ErrForbidden
	}

	if job.CompanyID != nil && *job.CompanyID == 0 {
		return ErrForbidden
	}

	if job.PropertyID != nil && *job.PropertyID == 0 {
		return ErrForbidden
	}

	var role, family, status string
	var err error

	if job.CompanyID == nil {
		err = tx.QueryRowContext(ctx, `
            SELECT role,
                   COALESCE(account_family, ''),
                   account_status
            FROM users
            WHERE id = $1
            FOR SHARE
        `, job.ClientID).Scan(
			&role, &family, &status,
		)
	} else {
		err = tx.QueryRowContext(ctx, `
            SELECT owner.role,
                   COALESCE(owner.account_family, ''),
                   owner.account_status
            FROM companies c
            JOIN users owner ON owner.id = c.owner_id
            JOIN users actor ON actor.id = $2
            WHERE c.id = $1
              AND c.account_type IN ('company', 'recruiter')
              AND owner.account_family = c.account_type
              AND owner.role = c.account_type
              AND (
                  c.account_type = 'company'
                  OR c.owner_id = actor.id
              )
              AND actor.account_status = 'active'
              AND (
                  c.owner_id = actor.id
                  OR EXISTS (
                      SELECT 1
                      FROM company_members cm
                      WHERE cm.company_id = c.id
                        AND cm.user_id = actor.id
                        AND cm.status = 'active'
                        AND cm.role IN ('owner', 'admin')
                        FOR SHARE OF cm
                  )
              )
            FOR SHARE OF c, owner, actor
        `, *job.CompanyID, job.ClientID).Scan(
			&role, &family, &status,
		)
	}

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	if !validPaidPublishingIdentity(
		role, family, status, job.CompanyID != nil,
	) {
		return ErrForbidden
	}

	if err := authorizePublishingPurpose(
		family,
		commercialpolicy.JobPurpose(purpose),
		job.ListingType,
		job.JobType,
		"",
	); err != nil {
		return err
	}

	if job.PropertyID == nil {
		return nil
	}

	var propertyType, propertyPurpose string

	err = tx.QueryRowContext(ctx, `
        SELECT property_type,
               COALESCE(property_purpose, '')
        FROM property_profiles
        WHERE id = $1
          AND is_active = true
          AND company_id IS NOT DISTINCT FROM $2::bigint
          AND (
              company_id IS NOT NULL
              OR owner_user_id = $3
          )
        FOR SHARE
    `, *job.PropertyID, job.CompanyID,
		job.ClientID).Scan(
		&propertyType, &propertyPurpose,
	)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrForbidden
	}

	if err != nil {
		return err
	}

	if err := authorizePropertyPurposeMatch(
		purpose, propertyPurpose,
	); err != nil {
		return err
	}

	return authorizePublishingPurpose(
		family,
		commercialpolicy.JobPurpose(purpose),
		job.ListingType,
		job.JobType,
		propertyType,
	)
}

func validPaidPublishingIdentity(
	role, family, status string,
	companyScoped bool,
) bool {
	if status != "active" {
		return false
	}

	if companyScoped {
		return (role == "company" && family == "company") ||
			(role == "recruiter" && family == "recruiter")
	}

	switch family {
	case "household", "business_client":
		return role == "client"
	case "company":
		return role == "company"
	case "recruiter":
		return role == "recruiter"
	default:
		return false
	}
}
