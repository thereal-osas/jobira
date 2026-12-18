package waitlist

import (
	"context"
	"database/sql"
	"errors"

	"github.com/rodrigueghenda/jobira/internal/adminaudit"
)

// Requests from people on the list, handled by an admin: leaving the list,
// and not wanting news and updates any more. The audit log records which
// entry and which admin, but not the person's details.

func (s *Service) Remove(ctx context.Context, signupID, adminID uint) error {
	if signupID == 0 || adminID == 0 {
		return ErrInvalidInput
	}

	return s.repo.Remove(ctx, signupID, adminID)
}

func (s *Service) StopMarketing(ctx context.Context, signupID, adminID uint) error {
	if signupID == 0 || adminID == 0 {
		return ErrInvalidInput
	}

	return s.repo.StopMarketing(ctx, signupID, adminID)
}

// Remove deletes the entry. People they referred stay on the list.
func (r *SQLRepository) Remove(ctx context.Context, signupID, adminID uint) error {
	return r.changeWithAudit(ctx, signupID, adminID, "waitlist.remove",
		`DELETE FROM waitlist_signups WHERE id = $1 RETURNING id`)
}

func (r *SQLRepository) StopMarketing(ctx context.Context, signupID, adminID uint) error {
	return r.changeWithAudit(ctx, signupID, adminID, "waitlist.stop_marketing",
		`UPDATE waitlist_signups SET marketing_consent = FALSE WHERE id = $1 RETURNING id`)
}

func (r *SQLRepository) changeWithAudit(ctx context.Context, signupID, adminID uint, action, query string) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	var id uint
	if err := tx.QueryRowContext(ctx, query, signupID).Scan(&id); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}

	if err := adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: adminID,
		Action:      action,
		TargetType:  "waitlist_signup",
		TargetID:    id,
		Reason:      "Request from the person on the waitlist",
	}); err != nil {
		return err
	}

	return tx.Commit()
}
