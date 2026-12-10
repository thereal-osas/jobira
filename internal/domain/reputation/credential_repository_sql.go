package reputation

import (
	"context"
	"database/sql"
	"strconv"
	"strings"
)

type CredentialRepository interface {
	GetCleanerCredentials(ctx context.Context, cleanerID uint) ([]CredentialEvidence, error)
	GetCleanerCredentialsBatch(ctx context.Context, cleanerIDs []uint) (map[uint][]CredentialEvidence, error)
}

type SQLCredentialRepository struct {
	db *sql.DB
}

func NewSQLCredentialRepository(db *sql.DB) *SQLCredentialRepository {
	return &SQLCredentialRepository{db: db}
}

func (r *SQLCredentialRepository) GetCleanerCredentials(
	ctx context.Context,
	cleanerID uint,
) ([]CredentialEvidence, error) {
	records, err := r.GetCleanerCredentialsBatch(ctx, []uint{cleanerID})
	if err != nil {
		return nil, err
	}

	return records[cleanerID], nil
}

func (r *SQLCredentialRepository) GetCleanerCredentialsBatch(
	ctx context.Context,
	cleanerIDs []uint,
) (map[uint][]CredentialEvidence, error) {
	result := make(map[uint][]CredentialEvidence)

	if len(cleanerIDs) == 0 {
		return result, nil
	}

	args := make([]any, 0, len(cleanerIDs))
	placeholders := make([]string, 0, len(cleanerIDs))

	for i, cleanerID := range cleanerIDs {
		args = append(args, cleanerID)
		placeholders = append(placeholders, "$"+strconv.Itoa(i+1))
	}

	query := `
SELECT user_id, verification_type, status, expires_at, company_id
FROM verification_requests
WHERE company_id IS NULL
  AND status = 'approved'
  AND (expires_at IS NULL OR expires_at > NOW())
  AND user_id IN (` + strings.Join(placeholders, ",") + `)
`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var cleanerID uint
		var evidence CredentialEvidence
		var expiresAt sql.NullTime
		var companyID sql.NullInt64

		if err := rows.Scan(
			&cleanerID,
			&evidence.VerificationType,
			&evidence.Status,
			&expiresAt,
			&companyID,
		); err != nil {
			return nil, err
		}

		if expiresAt.Valid {
			expiry := expiresAt.Time
			evidence.ExpiresAt = &expiry
		}

		if companyID.Valid {
			id := uint(companyID.Int64)
			evidence.CompanyID = &id
		}

		result[cleanerID] = append(result[cleanerID], evidence)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}

func (r *SQLCredentialRepository) GetCompanyCredentialsBatch(
	ctx context.Context,
	companyIDs []uint,
) (map[uint][]CredentialEvidence, error) {
	result := make(map[uint][]CredentialEvidence)

	if len(companyIDs) == 0 {
		return result, nil
	}

	args := make([]any, 0, len(companyIDs))
	placeholders := make([]string, 0, len(companyIDs))

	for i, companyID := range companyIDs {
		args = append(args, companyID)
		placeholders = append(placeholders, "$"+strconv.Itoa(i+1))
	}

	query := `
SELECT company_id, verification_type, status, expires_at
FROM verification_requests
WHERE company_id IS NOT NULL
  AND user_id IS NULL
  AND status = 'approved'
  AND (expires_at IS NULL OR expires_at > NOW())
  AND company_id IN (` + strings.Join(placeholders, ",") + `)
`

	rows, err := r.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	for rows.Next() {
		var companyID uint
		var evidence CredentialEvidence
		var expiresAt sql.NullTime

		if err := rows.Scan(
			&companyID,
			&evidence.VerificationType,
			&evidence.Status,
			&expiresAt,
		); err != nil {
			return nil, err
		}

		id := companyID
		evidence.CompanyID = &id

		if expiresAt.Valid {
			expiry := expiresAt.Time
			evidence.ExpiresAt = &expiry
		}

		result[companyID] = append(result[companyID], evidence)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return result, nil
}
