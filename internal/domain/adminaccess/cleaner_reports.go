package adminaccess

import (
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/adminaudit"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

const operationalCleanerReportsSQL = `
SELECT jsonb_build_object(
    'id', id,
    'client_id', client_id,
    'cleaner_id', cleaner_id,
    'reason', reason,
    'details', details,
    'status', status,
    'admin_notes', COALESCE(admin_notes, ''),
    'resolved_by', resolved_by,
    'resolved_at', resolved_at,
    'created_at', created_at
)
FROM cleaner_reports
ORDER BY id DESC
LIMIT $1 OFFSET $2
`

func (h *OperationsHandler) resolveCleanerReport(
	status string,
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
			response.Error(w, 400, "invalid report id")
			return
		}

		var req struct {
			Reason string `json:"reason"`
		}

		if !decodeManagementRequest(w, r, &req) {
			return
		}

		req.Reason = strings.TrimSpace(req.Reason)

		if !validModerationReason(req.Reason) {
			response.Error(w, 400, "resolution reason required")
			return
		}

		ctx := r.Context()
		tx, err := h.repo.db.BeginTx(ctx, nil)

		if err != nil {
			response.Error(w, 500, "transaction unavailable")
			return
		}

		defer tx.Rollback()

		err = authorizeModeration(
			ctx, tx, actor.UserID, ReportsModerate,
		)

		if err != nil {
			if errors.Is(err, ErrAccessDenied) {
				response.Error(w, 403, "forbidden")
			} else {
				response.Error(w, 500, "authorization unavailable")
			}
			return
		}

		var previous, previousNotes string

		err = tx.QueryRowContext(ctx, `
            SELECT status, COALESCE(admin_notes, '')
            FROM cleaner_reports
            WHERE id = $1
            FOR UPDATE
        `, id).Scan(&previous, &previousNotes)

		if errors.Is(err, sql.ErrNoRows) {
			response.Error(w, 404, "report unavailable")
			return
		}

		if err != nil {
			response.Error(w, 500, "report unavailable")
			return
		}

		if previous != "open" {
			response.Error(w, 409, "report already closed")
			return
		}

		_, err = tx.ExecContext(ctx, `
            UPDATE cleaner_reports
            SET status = $2,
                admin_notes = $3,
                resolved_by = $4,
                resolved_at = NOW(),
                updated_at = NOW()
            WHERE id = $1
        `, id, status, req.Reason, actor.UserID)

		if err != nil {
			response.Error(w, 500, "resolution failed")
			return
		}

		err = adminaudit.Record(ctx, tx, adminaudit.Entry{
			AdminUserID: actor.UserID,
			Action:      "report.status_update",
			TargetType:  "cleaner_report",
			TargetID:    uint(id),
			Reason:      req.Reason,
			PreviousState: map[string]string{
				"status":      previous,
				"admin_notes": previousNotes,
			},
			NewState: map[string]string{
				"status":      status,
				"admin_notes": req.Reason,
			},
		})

		if err != nil {
			response.Error(w, 500, "audit failed")
			return
		}

		if err := tx.Commit(); err != nil {
			response.Error(w, 500, "resolution failed")
			return
		}

		response.JSON(w, 200, map[string]interface{}{
			"report_id": id,
			"status":    status,
		})
	}
}

func RegisterOperationalCleanerReportRoutes(
	r chi.Router,
	repo *SQLRepository,
	authenticate func(http.Handler) http.Handler,
) {
	h := &OperationsHandler{repo: repo}

	r.With(
		authenticate,
		RequirePermission(repo, ReportsRead),
	).Get(
		"/admin/operations/cleaner-reports",
		h.list(operationalCleanerReportsSQL),
	)

	r.With(
		authenticate,
		RequirePermission(repo, ReportsModerate),
	).Post(
		"/admin/operations/cleaner-reports/{targetID}/resolve",
		h.resolveCleanerReport("resolved"),
	)

	r.With(
		authenticate,
		RequirePermission(repo, ReportsModerate),
	).Post(
		"/admin/operations/cleaner-reports/{targetID}/dismiss",
		h.resolveCleanerReport("dismissed"),
	)
}
