package adminaccess

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type OperationsHandler struct {
	repo *SQLRepository
}

const operationalUsersSQL = `
SELECT jsonb_build_object(
    'id', id,
    'full_name', full_name,
    'email', email,
    'role', role,
    'account_family', account_family,
    'account_status', account_status,
    'created_at', created_at
)
FROM users
WHERE role <> 'admin'
ORDER BY id DESC
LIMIT $1 OFFSET $2
`

const operationalJobsSQL = `
SELECT jsonb_build_object(
    'id', id,
    'client_id', client_id,
    'company_id', company_id,
    'title', title,
    'description', description,
    'job_type', job_type,
    'listing_type', listing_type,
    'status', status,
    'created_at', created_at
)
FROM jobs
ORDER BY id DESC
LIMIT $1 OFFSET $2
`

const operationalApplicationsSQL = `
SELECT jsonb_build_object(
        'moderation_flagged', EXISTS (
            SELECT 1
            FROM admin_audit_logs audit
            WHERE audit.target_type = 'application'
              AND audit.target_id = a.id
              AND audit.action = 'application.flag'
        ),
    'id', a.id,
    'job_id', a.job_id,
    'cleaner_id', a.cleaner_id,
    'cleaner_name', u.full_name,
    'status', a.status,
    'created_at', a.created_at
)
FROM applications a
JOIN users u ON u.id = a.cleaner_id
ORDER BY a.id DESC
LIMIT $1 OFFSET $2
`

const operationalBookingsSQL = `
SELECT jsonb_build_object(
    'id', id,
    'client_id', client_id,
    'cleaner_id', cleaner_id,
    'status', status
)
FROM bookings
ORDER BY id DESC
LIMIT $1 OFFSET $2
`

const operationalReportsSQL = `
SELECT jsonb_build_object(
    'reason', reason,
    'details', COALESCE(details, ''),
    'admin_notes', COALESCE(admin_notes, ''),
    'reviewed_by', reviewed_by,
    'reviewed_at', reviewed_at,
    'id', id,
    'reporter_id', reporter_id,
    'reported_user_id', reported_user_id,
    'job_id', job_id,
    'booking_id', booking_id,
    'report_type', report_type,
    'status', status
)
FROM reports
ORDER BY id DESC
LIMIT $1 OFFSET $2
`

const operationalAnalyticsSQL = `
SELECT jsonb_build_object(
    'registered_users', (
        SELECT COUNT(*) FROM users
        WHERE role <> 'admin'
    ),
    'active_users', (
        SELECT COUNT(*) FROM users
        WHERE role <> 'admin'
          AND account_status = 'active'
    ),
    'new_users_last_7_days', (
        SELECT COUNT(*) FROM users
        WHERE role <> 'admin'
          AND created_at >= NOW() - INTERVAL '7 days'
    ),
    'new_users_last_30_days', (
        SELECT COUNT(*) FROM users
        WHERE role <> 'admin'
          AND created_at >= NOW() - INTERVAL '30 days'
    ),
    'companies', (SELECT COUNT(*) FROM companies),
    'jobs', (SELECT COUNT(*) FROM jobs),
    'open_jobs', (
        SELECT COUNT(*) FROM jobs WHERE status = 'open'
    ),
    'applications', (SELECT COUNT(*) FROM applications),
    'bookings', (SELECT COUNT(*) FROM bookings),
    'completed_bookings', (
        SELECT COUNT(*) FROM bookings WHERE status = 'completed'
    ),
    'reports', (SELECT COUNT(*) FROM reports)
)
`

const operationalSubscriptionsSQL = `
SELECT jsonb_build_object(
    'user_id', s.user_id,
    'status', s.status,
    'plan_name', p.name,
    'subscription_tier', p.subscription_tier,
    'trial_ends_at', s.trial_ends_at,
    'current_period_end', s.current_period_end,
    'cancel_at', s.cancel_at
)
FROM user_subscriptions s
JOIN users u ON u.id = s.user_id
LEFT JOIN subscription_plans p ON p.id = s.plan_id
WHERE u.role <> 'admin'
ORDER BY s.id DESC
LIMIT $1 OFFSET $2
`

func operationsPagination(r *http.Request) (int, int, bool) {
	limit := 50
	offset := 0

	if value := r.URL.Query().Get("limit"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 1 || parsed > 100 {
			return 0, 0, false
		}

		limit = parsed
	}

	if value := r.URL.Query().Get("offset"); value != "" {
		parsed, err := strconv.Atoi(value)

		if err != nil || parsed < 0 || parsed > 1000000 {
			return 0, 0, false
		}

		offset = parsed
	}

	return limit, offset, true
}

func (h *OperationsHandler) list(query string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		limit, offset, valid := operationsPagination(r)

		if !valid {
			response.Error(w, 400, "invalid pagination")
			return
		}

		rows, err := h.repo.db.QueryContext(
			r.Context(), query, limit, offset,
		)

		if err != nil {
			response.Error(w, 500, "operational query failed")
			return
		}

		defer rows.Close()

		items := make([]json.RawMessage, 0)

		for rows.Next() {
			var raw []byte

			if err := rows.Scan(&raw); err != nil {
				response.Error(w, 500, "operational query failed")
				return
			}

			items = append(items, json.RawMessage(raw))
		}

		if err := rows.Err(); err != nil {
			response.Error(w, 500, "operational query failed")
			return
		}

		response.JSON(w, 200, map[string]interface{}{
			"items":  items,
			"limit":  limit,
			"offset": offset,
		})
	}
}

func (h *OperationsHandler) Analytics(
	w http.ResponseWriter,
	r *http.Request,
) {
	var raw []byte

	err := h.repo.db.QueryRowContext(
		r.Context(), operationalAnalyticsSQL,
	).Scan(&raw)

	if err != nil {
		response.Error(w, 500, "operational analytics unavailable")
		return
	}

	response.JSON(w, 200, json.RawMessage(raw))
}

func (h *OperationsHandler) Me(
	w http.ResponseWriter,
	r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	if actor.Role != "admin" && actor.Role != RestrictedRole {
		response.Error(w, 403, "forbidden")
		return
	}

	access, err := h.repo.Load(r.Context(), actor.UserID)

	if err != nil || !access.Enabled {
		response.Error(w, 403, "forbidden")
		return
	}

	if access.Restricted != (actor.Role == RestrictedRole) {
		response.Error(w, 403, "forbidden")
		return
	}

	w.Header().Set("Cache-Control", "no-store")

	response.JSON(w, 200, map[string]interface{}{
		"user_id":     actor.UserID,
		"role":        actor.Role,
		"restricted":  access.Restricted,
		"permissions": access.Permissions,
	})
}

func RegisterOperationsRoutes(
	r chi.Router,
	repo *SQLRepository,
	authenticate func(http.Handler) http.Handler,
) {
	handler := &OperationsHandler{repo: repo}

	r.With(authenticate).Get(
		"/admin/operations/me", handler.Me,
	)

	routes := []struct {
		path       string
		permission Permission
		handler    http.HandlerFunc
	}{
		{"/users", UsersRead, handler.list(operationalUsersSQL)},
		{"/jobs", JobsRead, handler.list(operationalJobsSQL)},
		{"/applications", ApplicationsRead, handler.list(operationalApplicationsSQL)},
		{"/bookings", BookingsRead, handler.list(operationalBookingsSQL)},
		{"/reports", ReportsRead, handler.list(operationalReportsSQL)},
		{"/subscriptions", SubscriptionStatusRead, handler.list(operationalSubscriptionsSQL)},
		{"/analytics", OperationalAnalyticsRead, handler.Analytics},
	}

	for _, route := range routes {
		r.With(
			authenticate,
			RequirePermission(repo, route.permission),
		).Get(
			"/admin/operations"+route.path,
			route.handler,
		)
	}
}
