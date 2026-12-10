package jobs

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/domain/commercialpolicy"
)

func (r *SQLRepository) ResolvePublishingFamily(
	ctx context.Context,
	userID uint,
	companyID *uint,
) (string, error) {
	if ctx == nil || userID == 0 {
		return "", ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return "", err
	}

	var role, family, status string
	var err error

	if companyID == nil {
		err = r.db.QueryRowContext(ctx, `
            SELECT role, COALESCE(account_family, ''), account_status
            FROM users
            WHERE id = $1
        `, userID).Scan(&role, &family, &status)
	} else {
		if *companyID == 0 {
			return "", ErrInvalidInput
		}

		err = r.db.QueryRowContext(ctx, `
            SELECT owner.role,
                   COALESCE(owner.account_family, ''),
                   owner.account_status
            FROM companies c
            JOIN users owner ON owner.id = c.owner_id
            JOIN users actor ON actor.id = $2
            WHERE c.id = $1
              AND c.account_type IN ('company', 'recruiter')
              AND owner.account_family = c.account_type
              AND (
                  c.account_type = 'company'
                  OR actor.id = c.owner_id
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
                  )
              )
        `, *companyID, userID).Scan(&role, &family, &status)
	}

	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrForbidden
	}

	if err != nil {
		return "", err
	}

	if !validPublishingIdentity(role, family, status) {
		return "", ErrForbidden
	}

	if companyID != nil && family != "company" && family != "recruiter" {
		return "", ErrForbidden
	}

	return family, nil
}

func validPublishingIdentity(role, family, status string) bool {
	if status != "active" {
		return false
	}

	switch family {
	case "household", "business_client":
		return role == "client"
	case "company":
		return role == "company"
	case "recruiter":
		return role == "recruiter"
	case "solo", "duo", "small_team":
		return role == "cleaner"
	default:
		return false
	}
}

func authorizePublishingPurpose(
	family string,
	purpose commercialpolicy.JobPurpose,
	listingType string,
	jobType string,
	propertyType string,
) error {
	if !commercialpolicy.ValidateJobClassification(
		family, purpose, listingType, jobType, propertyType,
	) {
		return ErrForbidden
	}

	return nil
}
