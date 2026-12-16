package adminaccess

import (
	"context"
	"database/sql"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/domain/profilemedia"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

const operationalMediaSQL = `
SELECT jsonb_build_object(
    'id', id,
    'moderation_status', moderation_status,
    'moderation_reason', moderation_reason,
    'moderated_at', moderated_at,
    'updated_at', updated_at
)
FROM profile_media
ORDER BY id DESC
LIMIT $1 OFFSET $2
`

type mediaModerationRequest struct {
	Reason string `json:"reason"`
}

func (h *OperationsHandler) moderateMedia(
	status profilemedia.ModerationStatus,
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
			response.Error(w, 400, "invalid media id")
			return
		}

		var req mediaModerationRequest

		if !decodeManagementRequest(w, r, &req) {
			return
		}

		req.Reason = strings.TrimSpace(req.Reason)

		if !validModerationReason(req.Reason) {
			response.Error(w, 400, "moderation reason required")
			return
		}

		repo := profilemedia.NewSQLRepository(h.repo.db)

		reviewerID := actor.UserID

		err = repo.ApplyModerationDecisionAuthorized(
			r.Context(),
			uint(id),
			profilemedia.ModerationPending,
			profilemedia.ModerationDecision{
				Status:   status,
				Provider: "admin",
				Reason:   req.Reason,
			},
			&reviewerID,
			func(ctx context.Context, tx *sql.Tx) error {
				return authorizeModeration(
					ctx, tx, reviewerID, MediaModerate,
				)
			},
		)

		switch {
		case errors.Is(err, ErrAccessDenied):
			response.Error(w, 403, "forbidden")
		case errors.Is(err, profilemedia.ErrMediaNotFound):
			response.Error(w, 404, "media unavailable")
		case errors.Is(err, profilemedia.ErrModerationConflict):
			response.Error(w, 409, "media status changed")
		case err != nil:
			response.Error(w, 500, "media moderation failed")
		default:
			response.JSON(w, 200, map[string]interface{}{
				"media_id":          id,
				"moderation_status": status,
			})
		}
	}
}

func RegisterOperationalMediaRoutes(
	r chi.Router,
	repo *SQLRepository,
	authenticate func(http.Handler) http.Handler,
) {
	h := &OperationsHandler{repo: repo}

	r.With(
		authenticate,
		RequirePermission(repo, MediaModerate),
	).Get(
		"/admin/operations/media",
		h.list(operationalMediaSQL),
	)

	r.With(
		authenticate,
		RequirePermission(repo, MediaModerate),
	).Post(
		"/admin/operations/media/{targetID}/approve",
		h.moderateMedia(profilemedia.ModerationApproved),
	)

	r.With(
		authenticate,
		RequirePermission(repo, MediaModerate),
	).Post(
		"/admin/operations/media/{targetID}/reject",
		h.moderateMedia(profilemedia.ModerationRejected),
	)
}
