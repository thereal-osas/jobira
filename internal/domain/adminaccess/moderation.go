package adminaccess

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

var errModerationConflict = errors.New("moderation conflict")

type moderationRequest struct {
	Reason string `json:"reason"`
}

type moderationAction struct {
	Permission Permission
	Target     string
	Action     string
}

func validModerationReason(reason string) bool {
	count := utf8.RuneCountInString(strings.TrimSpace(reason))
	return count > 0 && count <= 2000
}

func authorizeModeration(
	ctx context.Context,
	tx *sql.Tx,
	actorID uint,
	permission Permission,
) error {
	var role, status string

	err := tx.QueryRowContext(ctx, `
        SELECT role, account_status
        FROM users
        WHERE id = $1
        FOR SHARE
    `, actorID).Scan(&role, &status)

	if err != nil {
		return err
	}

	if role != "admin" || status != "active" {
		return ErrAccessDenied
	}

	var enabled bool

	err = tx.QueryRowContext(ctx, `
        SELECT enabled
        FROM restricted_administrators
        WHERE user_id = $1
        FOR SHARE
    `, actorID).Scan(&enabled)

	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}

	if err != nil {
		return err
	}

	if !enabled {
		return ErrAccessDenied
	}

	var granted string

	err = tx.QueryRowContext(ctx, `
        SELECT permission
        FROM restricted_administrator_permissions
        WHERE user_id = $1
          AND permission = $2
        FOR SHARE
    `, actorID, string(permission)).Scan(&granted)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrAccessDenied
	}

	return err
}

func (h *OperationsHandler) moderate(
	action moderationAction,
) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		actor, err := identity.FromContext(r.Context())

		if err != nil || actor.UserID == 0 {
			response.Error(w, 401, "unauthorized")
			return
		}

		id, err := strconv.ParseUint(
			chi.URLParam(r, "targetID"), 10, 64,
		)

		if err != nil || id == 0 {
			response.Error(w, 400, "invalid target")
			return
		}

		var req moderationRequest

		if !decodeManagementRequest(w, r, &req) {
			return
		}

		req.Reason = strings.TrimSpace(req.Reason)

		if !validModerationReason(req.Reason) {
			response.Error(w, 400, "moderation reason required")
			return
		}

		err = h.executeModeration(
			r.Context(), actor.UserID,
			uint(id), action, req.Reason,
		)

		switch {
		case errors.Is(err, ErrAccessDenied):
			response.Error(w, 403, "forbidden")
		case errors.Is(err, sql.ErrNoRows):
			response.Error(w, 404, "target unavailable")
		case errors.Is(err, errModerationConflict):
			response.Error(w, 409, "action unavailable")
		case err != nil:
			response.Error(w, 500, "moderation failed")
		default:
			response.JSON(w, 200, map[string]interface{}{
				"target_id": id,
				"action":    action.Action,
				"recorded":  true,
			})
		}
	}
}

func (h *OperationsHandler) executeModeration(
	ctx context.Context,
	actorID, targetID uint,
	action moderationAction,
	reason string,
) error {
	tx, err := h.repo.db.BeginTx(ctx, nil)

	if err != nil {
		return err
	}

	defer tx.Rollback()

	if err := authorizeModeration(
		ctx, tx, actorID, action.Permission,
	); err != nil {
		return err
	}

	var previous, next string

	switch action.Action {
	case "user.suspend":
		if actorID == targetID {
			return ErrAccessDenied
		}

		var role string

		err = tx.QueryRowContext(ctx, `
            SELECT role, account_status
            FROM users
            WHERE id = $1
            FOR UPDATE
        `, targetID).Scan(&role, &previous)

		if err != nil {
			return err
		}

		if role == "admin" {
			return ErrAccessDenied
		}

		if previous != "active" {
			return errModerationConflict
		}

		next = "suspended"

		_, err = tx.ExecContext(ctx, `
            UPDATE users
            SET account_status = 'suspended',
                suspension_reason = $2,
                suspended_by = $3,
                suspended_at = NOW(),
                updated_at = NOW()
            WHERE id = $1
        `, targetID, reason, actorID)

	case "user.reactivate":
		if actorID == targetID {
			return ErrAccessDenied
		}

		var role string

		err = tx.QueryRowContext(ctx, `
            SELECT role, account_status
            FROM users
            WHERE id = $1
            FOR UPDATE
        `, targetID).Scan(&role, &previous)

		if err != nil {
			return err
		}

		if role == "admin" {
			return ErrAccessDenied
		}

		if previous != "suspended" {
			return errModerationConflict
		}

		next = "active"

		_, err = tx.ExecContext(ctx, `
            UPDATE users
            SET account_status = 'active',
                updated_at = NOW()
            WHERE id = $1
        `, targetID)

	case "job.pause":
		err = tx.QueryRowContext(ctx, `
            SELECT status FROM jobs
            WHERE id = $1
            FOR UPDATE
        `, targetID).Scan(&previous)

		if err != nil {
			return err
		}

		if previous != "open" {
			return errModerationConflict
		}

		next = "paused"

		_, err = tx.ExecContext(ctx, `
            UPDATE jobs
            SET status = 'paused',
                updated_at = NOW()
            WHERE id = $1
        `, targetID)

	case "application.flag":
		err = tx.QueryRowContext(ctx, `
            SELECT status FROM applications
            WHERE id = $1
            FOR SHARE
        `, targetID).Scan(&previous)

		if err != nil {
			return err
		}

		next = previous

	case "report.review", "report.resolve", "report.dismiss":
		err = tx.QueryRowContext(ctx, `
            SELECT status FROM reports
            WHERE id = $1
            FOR UPDATE
        `, targetID).Scan(&previous)

		if err != nil {
			return err
		}

		if previous != "open" && previous != "reviewing" {
			return errModerationConflict
		}

		switch action.Action {
		case "report.review":
			next = "reviewing"
		case "report.resolve":
			next = "resolved"
		case "report.dismiss":
			next = "dismissed"
		}

		if previous == next {
			return errModerationConflict
		}

		_, err = tx.ExecContext(ctx, `
            UPDATE reports
            SET status = $2,
                admin_notes = $3,
                reviewed_by = $4,
                reviewed_at = NOW(),
                updated_at = NOW()
            WHERE id = $1
        `, targetID, next, reason, actorID)

	default:
		return ErrAccessDenied
	}

	if err != nil {
		return err
	}

	err = adminaudit.Record(ctx, tx, adminaudit.Entry{
		AdminUserID: actorID,
		Action:      action.Action,
		TargetType:  action.Target,
		TargetID:    targetID,
		Reason:      reason,
		PreviousState: map[string]string{
			"status": previous,
		},
		NewState: map[string]string{
			"status": next,
		},
	})

	if err != nil {
		return err
	}

	return tx.Commit()
}

func RegisterOperationalModerationRoutes(
	r chi.Router,
	repo *SQLRepository,
	authenticate func(http.Handler) http.Handler,
) {
	handler := &OperationsHandler{repo: repo}

	routes := []struct {
		Path   string
		Action moderationAction
	}{
		{
			"/users/{targetID}/suspend",
			moderationAction{
				UsersModerate, "user", "user.suspend",
			},
		},
		{
			"/users/{targetID}/reactivate",
			moderationAction{
				UsersModerate, "user", "user.reactivate",
			},
		},
		{
			"/jobs/{targetID}/pause",
			moderationAction{
				JobsModerate, "job", "job.pause",
			},
		},
		{
			"/applications/{targetID}/flag",
			moderationAction{
				ApplicationsModerate,
				"application",
				"application.flag",
			},
		},
		{
			"/reports/{targetID}/resolve",
			moderationAction{
				ReportsModerate, "report", "report.resolve",
			},
		},
		{
			"/reports/{targetID}/dismiss",
			moderationAction{
				ReportsModerate, "report", "report.dismiss",
			},
		},
		{
			"/reports/{targetID}/review",
			moderationAction{
				ReportsModerate, "report", "report.review",
			},
		},
	}

	for _, route := range routes {
		r.With(
			authenticate,
			RequirePermission(repo, route.Action.Permission),
		).Post(
			"/admin/operations"+route.Path,
			handler.moderate(route.Action),
		)
	}
}
