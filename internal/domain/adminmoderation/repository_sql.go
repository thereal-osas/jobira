package adminmoderation

import (
	"context"
	"database/sql"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"time"
)

type SQLRepository struct {
	db *sql.DB
}

func NewSQLRepository(db *sql.DB) *SQLRepository {
	return &SQLRepository{db: db}
}

func (r *SQLRepository) ListReports(ctx context.Context) ([]CleanerReportAdminView, error) {
	query := `
		SELECT
			id,
			client_id,
			cleaner_id,
			reason,
			details,
			status,
			COALESCE(admin_notes, ''),
			resolved_by,
			resolved_at,
			created_at,
			updated_at
		FROM cleaner_reports
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reports []CleanerReportAdminView

	for rows.Next() {
		var report CleanerReportAdminView
		var resolvedAt sql.NullTime

		err := rows.Scan(
			&report.ID,
			&report.ClientID,
			&report.CleanerID,
			&report.Reason,
			&report.Details,
			&report.Status,
			&report.AdminNotes,
			&report.ResolvedBy,
			&resolvedAt,
			&report.CreatedAt,
			&report.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if resolvedAt.Valid {
			report.ResolvedAt = &resolvedAt.Time
		}
		reports = append(reports, report)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return reports, nil
}

func (r *SQLRepository) ListOpenReports(ctx context.Context) ([]CleanerReportAdminView, error) {
	query := `
		SELECT
			id,
			client_id,
			cleaner_id,
			reason,
			details,
			status,
			COALESCE(admin_notes, ''),
			resolved_by,
			resolved_at,
			created_at,
			updated_at
		FROM cleaner_reports
		WHERE status = 'open'
		ORDER BY created_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var reports []CleanerReportAdminView

	for rows.Next() {
		var report CleanerReportAdminView
		var resolvedAt sql.NullTime

		err := rows.Scan(
			&report.ID,
			&report.ClientID,
			&report.CleanerID,
			&report.Reason,
			&report.Details,
			&report.Status,
			&report.AdminNotes,
			&report.ResolvedBy,
			&resolvedAt,
			&report.CreatedAt,
			&report.UpdatedAt,
		)
		if err != nil {
			return nil, err
		}

		if resolvedAt.Valid {
			report.ResolvedAt = &resolvedAt.Time
		}

		reports = append(reports, report)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return reports, nil
}

func (r *SQLRepository) UpdateReportStatus(
	ctx context.Context,
	reportID uint,
	adminID uint,
	status string,
	adminNote string,
) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()

	var previousStatus string
	var previousAdminNote string

	err = tx.QueryRowContext(
		ctx,
		`
		SELECT
			status,
			COALESCE(admin_notes, '')
		FROM cleaner_reports
		WHERE id = $1
		FOR UPDATE
		`,
		reportID,
	).Scan(
		&previousStatus,
		&previousAdminNote,
	)
	if err == sql.ErrNoRows {
		return ErrReportNotFound
	}
	if err != nil {
		return err
	}

	now := time.Now()

	result, err := tx.ExecContext(
		ctx,
		`
		UPDATE cleaner_reports
		SET
			status = $1,
			admin_notes = $2,
			resolved_by = $3,
			resolved_at = $4,
			updated_at = $5
		WHERE id = $6
		`,
		status,
		adminNote,
		adminID,
		now,
		now,
		reportID,
	)
	if err != nil {
		return err
	}

	rowsAffected, err := result.RowsAffected()
	if err != nil {
		return err
	}

	if rowsAffected != 1 {
		return ErrReportNotFound
	}

	err = adminaudit.Record(
		ctx,
		tx,
		adminaudit.Entry{
			AdminUserID: adminID,
			Action:      "report.status_update",
			TargetType:  "cleaner_report",
			TargetID:    reportID,
			PreviousState: map[string]string{
				"status":      previousStatus,
				"admin_notes": previousAdminNote,
			},
			NewState: map[string]string{
				"status":      status,
				"admin_notes": adminNote,
			},
		},
	)
	if err != nil {
		return err
	}

	return tx.Commit()
}

func (r *SQLRepository) ListBlockCleaners(ctx context.Context) ([]BlockedCleanerAdminView, error) {
	query := `
		SELECT
			id,
			client_id,
			cleaner_id,
			reason,
			created_at
		FROM blocked_cleaners
		ORDER BY created_at DESC
	`
	rows, err := r.db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var blocks []BlockedCleanerAdminView

	for rows.Next() {
		var block BlockedCleanerAdminView

		err := rows.Scan(
			&block.ID,
			&block.ClientID,
			&block.CleanerID,
			&block.Reason,
			&block.CreatedAt,
		)
		if err != nil {
			return nil, err
		}

		blocks = append(blocks, block)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return blocks, nil
}

func (r *SQLRepository) ListNoShowReviews(ctx context.Context, since time.Time) ([]NoShowReviewAdminView, error) {
	const query = `
		SELECT
			cleaner_id,
			COUNT(*) AS confirmed_no_shows,
			MAX(no_show_reviewed_at) AS last_confirmed_at
		FROM bookings
		WHERE no_show_status = 'confirmed'
		  AND no_show_reviewed_at >= $1
		GROUP BY cleaner_id
		HAVING COUNT(*) >= 3
		ORDER BY confirmed_no_shows DESC, last_confirmed_at DESC
	`

	rows, err := r.db.QueryContext(ctx, query, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	reviews := make([]NoShowReviewAdminView, 0)

	for rows.Next() {
		var review NoShowReviewAdminView

		if err := rows.Scan(
			&review.CleanerID,
			&review.ConfirmedNoShows,
			&review.LastConfirmedAt,
		); err != nil {
			return nil, err
		}

		reviews = append(reviews, review)
	}

	if err := rows.Err(); err != nil {
		return nil, err
	}

	return reviews, nil
}
