package verifications

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type DBSAccessSummary struct {
	CleanerID   uint       `json:"cleaner_id"`
	JobID       uint       `json:"job_id"`
	Verified    bool       `json:"verified"`
	ReviewedAt  *time.Time `json:"reviewed_at,omitempty"`
	ReviewDueAt *time.Time `json:"review_due_at,omitempty"`
}

func (r *SQLRepository) GetJobDBSSummary(
	ctx context.Context,
	clientID, jobID, cleanerID uint,
) (*DBSAccessSummary, error) {
	if clientID == 0 || jobID == 0 || cleanerID == 0 {
		return nil, ErrInvalidInput
	}

	tx, err := r.db.BeginTx(ctx, &sql.TxOptions{
		Isolation: sql.LevelRepeatableRead,
		ReadOnly:  true,
	})
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()

	var allowed bool

	err = tx.QueryRowContext(ctx, `
        SELECT EXISTS (
            SELECT 1
            FROM jobs j
            JOIN applications a ON a.job_id = j.id
            JOIN users client ON client.id = j.client_id
            JOIN users cleaner ON cleaner.id = a.cleaner_id
            WHERE j.id = $1
              AND j.client_id = $2
              AND a.cleaner_id = $3
              AND client.account_status = 'active'
              AND cleaner.account_status = 'active'
              AND j.status = 'open'
              AND j.job_purpose IN (
                  'personal_cleaning',
                  'rental_cleaning',
                  'airbnb_cleaning',
                  'commercial_cleaning',
                  'recruitment'
              )
              AND a.status IN (
                  'pending',
                  'shortlisted',
                  'invited',
                  'accepted'
              )
        )
    `, jobID, clientID, cleanerID).Scan(&allowed)

	if err != nil {
		return nil, err
	}

	if !allowed {
		return nil, ErrForbidden
	}

	result := &DBSAccessSummary{
		CleanerID: cleanerID,
		JobID:     jobID,
	}

	err = tx.QueryRowContext(ctx, `
        SELECT
            v.reviewed_at,
            v.expires_at
        FROM verification_requests v
        JOIN kyc_uploads k ON k.id = v.kyc_upload_id
        WHERE v.user_id = $1
          AND v.company_id IS NULL
          AND v.verification_type = 'dbs_check'
          AND v.status = 'approved'
          AND v.reviewed_at IS NOT NULL
          AND v.reviewed_by IS NOT NULL
          AND (
              v.expires_at IS NULL
              OR v.expires_at > CURRENT_TIMESTAMP AT TIME ZONE 'UTC'
          )
          AND k.owner_type = 'users'
          AND k.owner_id = $1
          AND k.user_id = $1
          AND k.status = 'consumed'
          AND k.version_id IS NOT NULL
        ORDER BY v.reviewed_at DESC, v.id DESC
        LIMIT 1
    `, cleanerID).Scan(
		&result.ReviewedAt,
		&result.ReviewDueAt,
	)

	switch {
	case errors.Is(err, sql.ErrNoRows):
		result.Verified = false
	case err != nil:
		return nil, err
	default:
		result.Verified = true
	}

	if err := tx.Commit(); err != nil {
		return nil, err
	}

	return result, nil
}
