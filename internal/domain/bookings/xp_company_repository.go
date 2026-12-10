package bookings

import "context"

type CompanyPlacementCounter interface {
	CountCompanyCompletedPlacements(ctx context.Context, companyID uint) (int, error)
}

func (r *SQLRepository) CountCompanyCompletedPlacements(ctx context.Context, companyID uint) (int, error) {
	if companyID == 0 {
		return 0, ErrInvalidInput
	}

	const query = `
		SELECT COUNT(*)
		FROM bookings
		WHERE provider_company_id = $1
			AND status = 'closed'
			AND closure_status = 'client_confirmed'
			AND client_confirmed_completion = TRUE
	`

	var count int

	if err := r.db.QueryRowContext(
		ctx,
		query,
		companyID,
	).Scan(&count); err != nil {
		return 0, err
	}

	return count, nil
}
