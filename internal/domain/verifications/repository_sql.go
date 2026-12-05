package verifications

import (
	"context"
	"database/sql"
	"errors"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

type verificationScanner interface {
	Scan(dest ...any) error
}

func scanVerification(
	scanner verificationScanner,
) (VerificationRequest, error) {
	var request VerificationRequest
	var userID sql.NullInt64
	var companyID sql.NullInt64
	var submittedBy sql.NullInt64

	var reviewedBy sql.NullInt64
	var reviewedAt sql.NullTime
	var expiresAt sql.NullTime

	err := scanner.Scan(
		&request.ID,
		&userID,
		&request.VerificationType,
		&request.DocumentURL,
		&request.Status,
		&request.AdminNotes,
		&reviewedBy,
		&reviewedAt,
		&request.CreatedAt,
		&request.UpdatedAt,
		&expiresAt,
		&request.VerificationMethod,
		&request.EvidenceReference,
		&request.CompanyID,
		&request.SubmittedBy,
	)
	if err != nil {
		return VerificationRequest{}, err
	}

	if userID.Valid {
		request.UserID = uint(userID.Int64)
	}

	if companyID.Valid {
		value := uint(companyID.Int64)
		request.CompanyID = &value
	}

	if submittedBy.Valid {
		value := uint(submittedBy.Int64)
		request.SubmittedBy = &value
	}

	if reviewedBy.Valid {
		value := uint(reviewedBy.Int64)
		request.ReviewedBy = &value
	}

	if reviewedAt.Valid {
		request.ReviewedAt = &reviewedAt.Time
	}

	if expiresAt.Valid {
		request.ExpiredAt = &expiresAt.Time
	}

	return request, nil
}

func (r *SQLRepository) Create(ctx context.Context, request *VerificationRequest) error {
	if request == nil {
		return ErrInvalidInput
	}

	var userID any
	var companyID any
	var submittedBy any

	if request.CompanyID != nil {
		if *request.CompanyID == 0 || request.UserID != 0 ||
			request.SubmittedBy == nil || *request.SubmittedBy == 0 {
			return ErrInvalidInput
		}

		companyID = *request.CompanyID
		submittedBy = *request.SubmittedBy
	} else {
		if request.UserID == 0 {
			return ErrInvalidInput
		}

		userID = request.UserID
		submittedBy = request.UserID
	}

	query := `
        INSERT INTO verification_requests (
            user_id,
            company_id,
            submitted_by,
            verification_type,
            document_url,
            status,
            created_at,
            updated_at
        )
        VALUES ($1, $2, $3, $4, $5, $6, $7, $7)
        RETURNING id, created_at, updated_at
    `

	now := time.Now()

	err := r.db.QueryRowContext(
		ctx,
		query,
		userID,
		companyID,
		submittedBy,
		request.VerificationType,
		request.DocumentURL,
		request.Status,
		now,
	).Scan(
		&request.ID,
		&request.CreatedAt,
		&request.UpdatedAt,
	)

	if err != nil {
		return err
	}

	if request.CompanyID == nil {
		submitter := request.UserID
		request.SubmittedBy = &submitter
	}

	return nil
}

func (r *SQLRepository) GetByID(ctx context.Context, id uint) (*VerificationRequest, error) {
	query := `
		SELECT
			id,
			user_id,
			verification_type,
			document_url,
			status,
			COALESCE(admin_notes, ''),
			reviewed_by,
			reviewed_at,
			created_at,
			updated_at,
			expires_at,
			COALESCE(verification_method, ''),
			COALESCE(evidence_reference, ''),
			company_id,
			submitted_by
		FROM verification_requests
		WHERE id = $1
		LIMIT 1
	`

	request, err := scanVerification(
		r.db.QueryRowContext(ctx, query, id),
	)

	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrVerificationNotFound
	}

	if err != nil {
		return nil, err
	}

	return &request, nil
}

func (r *SQLRepository) ListByUserID(ctx context.Context, userID uint) ([]VerificationRequest, error) {
	query := `
		SELECT
			id,
			user_id,
			verification_type,
			document_url,
			status,
			COALESCE(admin_notes, ''),
			reviewed_by,
			reviewed_at,
			created_at,
			updated_at,
			expires_at,
			COALESCE(verification_method, ''),
			COALESCE(evidence_reference, ''),
			company_id,
			submitted_by
		FROM verification_requests
		WHERE user_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []VerificationRequest

	for rows.Next() {
		request, err := scanVerification(rows)
		if err != nil {
			return nil, err
		}

		requests = append(requests, request)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return requests, nil

}

func (r *SQLRepository) ListByCompanyID(ctx context.Context, companyID uint) ([]VerificationRequest, error) {
	query := `
		SELECT
			id,
			user_id,
			verification_type,
			document_url,
			status,
			COALESCE(admin_notes, ''),
			reviewed_by,
			reviewed_at,
			created_at,
			updated_at,
			expires_at,
			COALESCE(verification_method, ''),
			COALESCE(evidence_reference, ''),
			company_id,
			submitted_by
		FROM verification_requests
		WHERE company_id = $1
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, companyID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []VerificationRequest

	for rows.Next() {
		request, err := scanVerification(rows)
		if err != nil {
			return nil, err
		}

		requests = append(requests, request)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return requests, nil
}

func (r *SQLRepository) ListAll(ctx context.Context) ([]VerificationRequest, error) {
	query := `
		SELECT
			id,
			user_id,
			verification_type,
			document_url,
			status,
			COALESCE(admin_notes, ''),
			reviewed_by,
			reviewed_at,
			created_at,
			updated_at,
			expires_at,
			COALESCE(verification_method, ''),
			COALESCE(evidence_reference, ''),
			company_id,
			submitted_by
		FROM verification_requests
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []VerificationRequest

	for rows.Next() {
		request, err := scanVerification(rows)
		if err != nil {
			return nil, err
		}

		requests = append(requests, request)

	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return requests, nil
}

func (r *SQLRepository) ListPending(ctx context.Context) ([]VerificationRequest, error) {
	query := `
		SELECT
			id,
			user_id,
			verification_type,
			document_url,
			status,
			COALESCE(admin_notes, ''),
			reviewed_by,
			reviewed_at,
			created_at,
			updated_at,
			expires_at,
			COALESCE(verification_method, ''),
			COALESCE(evidence_reference, ''),
			company_id,
			submitted_by
		FROM verification_requests
		WHERE status = 'pending'
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var requests []VerificationRequest

	for rows.Next() {
		request, err := scanVerification(rows)
		if err != nil {
			return nil, err
		}

		requests = append(requests, request)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return requests, nil

}

func (r *SQLRepository) Review(ctx context.Context, requestID uint, status string, adminNotes string, adminID uint) error {
	query := `
		UPDATE verification_requests
		SET
			status = $1,
			admin_notes = $2,
			reviewed_by = $3,
			reviewed_at = $4,
			updated_at = $4
		WHERE id = $5
    AND status = 'pending'
	`

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string

	err = tx.QueryRowContext(ctx, `
    SELECT status
    FROM verification_requests
    WHERE id = $1
    FOR UPDATE
`, requestID).Scan(&previousStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrVerificationNotFound
	}
	if err != nil {
		return err
	}
	if previousStatus != "pending" {
		return ErrVerificationAlreadyReviewed
	}
	now := time.Now()

	result, err := tx.ExecContext(
		ctx,
		query,
		status,
		adminNotes,
		adminID,
		now,
		requestID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		var existingStatus string

		err := tx.QueryRowContext(
			ctx,
			`SELECT status FROM verification_requests WHERE id = $1`,
			requestID,
		).Scan(&existingStatus)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrVerificationNotFound
		}

		if err != nil {
			return err
		}

		return ErrVerificationAlreadyReviewed
	}

	action := "verification.review"

	switch status {
	case "approved":
		action = "verification.approve"
	case "rejected":
		action = "verification.reject"
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: adminID,
		Action:      action,
		TargetType:  "verification_request",
		TargetID:    requestID,
		PreviousState: map[string]string{
			"status": previousStatus,
		},
		NewState: map[string]string{
			"status": status,
		},
	})
	if err != nil {
		return err
	}

	if err := awardLifetimeCredentialTx(ctx, tx, requestID); err != nil {
		return err
	}

	return tx.Commit()
}

// ReviewWithEvidence records a verifications decision and its supporting metadata
func (r *SQLRepository) ReviewWithEvidence(ctx context.Context, requestID uint, adminID uint, req ReviewVerificationRequest) error {
	query := `
		UPDATE verification_requests
		SET
			status = $1,
			admin_notes = $2,
			reviewed_by = $3,
			reviewed_at = $4,
			updated_at = $4,
			expires_at = $5,
			verification_method = $6,
			evidence_reference = $7
		WHERE id = $8
			AND status = 'pending'
	`

	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string

	err = tx.QueryRowContext(ctx, `
    SELECT status
    FROM verification_requests
    WHERE id = $1
    FOR UPDATE
`, requestID).Scan(&previousStatus)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrVerificationNotFound
	}
	if err != nil {
		return err
	}
	if previousStatus != "pending" {
		return ErrVerificationAlreadyReviewed
	}
	now := time.Now()

	result, err := tx.ExecContext(
		ctx,
		query,
		req.Status,
		req.AdminNotes,
		adminID,
		now,
		req.ExpiresAt,
		req.VerificationMethod,
		req.EvidenceReference,
		requestID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected == 0 {
		var existingStatus string

		err := tx.QueryRowContext(
			ctx,
			`SELECT status FROM verification_requests WHERE id = $1`,
			requestID,
		).Scan(&existingStatus)

		if errors.Is(err, sql.ErrNoRows) {
			return ErrVerificationNotFound
		}

		if err != nil {
			return err
		}

		return ErrVerificationAlreadyReviewed
	}

	action := "verification.review"

	switch req.Status {
	case "approved":
		action = "verification.approve"
	case "rejected":
		action = "verification.reject"
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: adminID,
		Action:      action,
		TargetType:  "verification_request",
		TargetID:    requestID,
		PreviousState: map[string]string{
			"status": previousStatus,
		},
		NewState: map[string]string{
			"status": req.Status,
		},
	})
	if err != nil {
		return err
	}

	if err := awardLifetimeCredentialTx(ctx, tx, requestID); err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) ListExpiringRightToWork(ctx context.Context, now time.Time, within time.Duration) ([]VerificationRequest, error) {
	if within <= 0 {
		return []VerificationRequest{}, nil
	}

	query := `
		SELECT
			id,
			user_id,
			verification_type,
			document_url,
			status,
			COALESCE(admin_notes, ''),
			reviewed_by,
			reviewed_at,
			created_at,
			updated_at,
			expires_at,
			COALESCE(verification_method, ''),
			COALESCE(evidence_reference, ''),
			company_id,
			submitted_by
		FROM verification_requests
		WHERE verification_type = $1
			AND status = $2
			AND expires_at > $3
			AND expires_at <= $4
		ORDER BY expires_at ASC, id ASC
	`

	rows, err := r.db.QueryContext(
		ctx,
		query,
		VerificationTypeRightToWork,
		StatusApproved,
		now,
		now.Add(within),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	requests := make([]VerificationRequest, 0)

	for rows.Next() {
		request, err := scanVerification(rows)
		if err != nil {
			return nil, err
		}

		requests = append(requests, request)
	}

	return requests, nil
}
