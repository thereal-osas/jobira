package jobs

import "context"

// authorizeWorkspaceCreation validates workspace and property
// eligibility without exposing private property information.
func (r *SQLRepository) authorizeWorkspaceCreation(
	ctx context.Context,
	requesterID uint,
	req CreateJobRequest,
) error {
	if ctx == nil || requesterID == 0 {
		return ErrInvalidInput
	}

	if err := ctx.Err(); err != nil {
		return err
	}

	if req.CompanyID == nil || *req.CompanyID == 0 ||
		req.PropertyID == nil || *req.PropertyID == 0 {
		return ErrForbidden
	}

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	job := &Job{
		ClientID:    requesterID,
		CompanyID:   req.CompanyID,
		PropertyID:  req.PropertyID,
		JobPurpose:  req.JobPurpose,
		ListingType: req.ListingType,
		JobType:     req.JobType,
	}

	if err := authorizeTransactionalJobPurpose(
		ctx, tx, job, job.JobPurpose,
	); err != nil {
		return err
	}

	return tx.Commit()
}
