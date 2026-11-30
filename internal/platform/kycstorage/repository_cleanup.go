package kycstorage

import (
	"context"
	"errors"
	"time"
)

type CleanupCandidate struct {
	ID        int64
	ObjectKey string
	VersionID string
	Status    string
	ExpiresAt time.Time
}

var ErrInvalidCleanupQuery = errors.New("invalid KYC cleanup query")

// ListCleanupCandidates identifies expired, unlinked uploads.
// It never modifies database records or S3 objects.
func (r *SQLRepository) ListCleanupCandidates(
	ctx context.Context,
	cutoff time.Time,
	limit int,
) ([]CleanupCandidate, error) {
	if r == nil || r.db == nil ||
		ctx == nil ||
		cutoff.IsZero() ||
		limit < 1 || limit > 500 {
		return nil, ErrInvalidCleanupQuery
	}

	rows, err := r.db.QueryContext(ctx, `
SELECT
ku.id,
ku.object_key,
COALESCE(ku.version_id, ''),
ku.status,
ku.expires_at
FROM public.kyc_uploads ku
WHERE ku.status IN ('pending', 'verified')
  AND ku.expires_at < $1
  AND NOT EXISTS (
  SELECT 1
  FROM public.verification_requests vr
  WHERE vr.kyc_upload_id = ku.id
  )
ORDER BY ku.expires_at ASC, ku.id ASC
LIMIT $2
`, cutoff, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	candidates := make([]CleanupCandidate, 0)

	for rows.Next() {
		var candidate CleanupCandidate

		if err := rows.Scan(
			&candidate.ID,
			&candidate.ObjectKey,
			&candidate.VersionID,
			&candidate.Status,
			&candidate.ExpiresAt,
		); err != nil {
			return nil, err
		}

		candidates = append(candidates, candidate)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return candidates, nil
}
