package adminaccess

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

type ManagementHandler struct {
	repo *SQLRepository
}

func NewManagementHandler(repo *SQLRepository) *ManagementHandler {
	return &ManagementHandler{repo: repo}
}

func decodeManagementRequest(
	w http.ResponseWriter,
	r *http.Request,
	target interface{},
) bool {
	r.Body = http.MaxBytesReader(w, r.Body, 16384)

	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()

	if err := decoder.Decode(target); err != nil {
		response.Error(w, 400, "invalid request")
		return false
	}

	var extra interface{}

	if err := decoder.Decode(&extra); err != io.EOF {
		response.Error(w, 400, "invalid request")
		return false
	}

	return true
}

func managementError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, ErrAccessDenied):
		response.Error(w, 403, "forbidden")
	case errors.Is(err, ErrInvalidManagementInput):
		response.Error(w, 400, "invalid administrator input")
	default:
		response.Error(w, 500, "administrator management failed")
	}
}

func (h *ManagementHandler) Create(
	w http.ResponseWriter,
	r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	var req CreateRequest

	if !decodeManagementRequest(w, r, &req) {
		return
	}

	id, err := h.repo.CreateRestricted(
		r.Context(), actor.UserID, req,
	)

	if err != nil {
		managementError(w, err)
		return
	}

	response.JSON(w, 201, map[string]interface{}{
		"user_id": id,
		"enabled": false,
		"role":    RestrictedRole,
	})
}

func (h *ManagementHandler) Update(
	w http.ResponseWriter,
	r *http.Request,
) {
	actor, err := identity.FromContext(r.Context())

	if err != nil || actor.UserID == 0 {
		response.Error(w, 401, "unauthorized")
		return
	}

	id, err := strconv.ParseUint(
		chi.URLParam(r, "userID"), 10, 64,
	)

	if err != nil || id == 0 {
		response.Error(w, 400, "invalid administrator id")
		return
	}

	var req UpdateRequest

	if !decodeManagementRequest(w, r, &req) {
		return
	}

	err = h.repo.UpdateRestricted(
		r.Context(), actor.UserID, uint(id), req,
	)

	if err != nil {
		managementError(w, err)
		return
	}

	response.JSON(w, 200, map[string]interface{}{
		"user_id":     id,
		"enabled":     req.Enabled,
		"permissions": req.Permissions,
	})
}

func (h *ManagementHandler) List(
	w http.ResponseWriter,
	r *http.Request,
) {
	rows, err := h.repo.db.QueryContext(r.Context(), `
        SELECT
            u.id, u.full_name, u.email,
            u.account_status, ra.enabled,
            ra.created_by
        FROM restricted_administrators ra
        JOIN users u ON u.id = ra.user_id
        ORDER BY u.id
    `)

	if err != nil {
		managementError(w, err)
		return
	}

	defer rows.Close()

	type item struct {
		UserID        uint   `json:"user_id"`
		FullName      string `json:"full_name"`
		Email         string `json:"email"`
		AccountStatus string `json:"account_status"`
		Enabled       bool   `json:"enabled"`
		CreatedBy     uint   `json:"created_by"`
	}

	result := make([]item, 0)

	for rows.Next() {
		var entry item

		if err := rows.Scan(
			&entry.UserID,
			&entry.FullName,
			&entry.Email,
			&entry.AccountStatus,
			&entry.Enabled,
			&entry.CreatedBy,
		); err != nil {
			managementError(w, err)
			return
		}

		result = append(result, entry)
	}

	if err := rows.Err(); err != nil {
		managementError(w, err)
		return
	}

	response.JSON(w, 200, result)
}

func (h *ManagementHandler) Permissions(
	w http.ResponseWriter,
	r *http.Request,
) {
	id, err := strconv.ParseUint(
		chi.URLParam(r, "userID"), 10, 64,
	)

	if err != nil || id == 0 {
		response.Error(w, 400, "invalid administrator id")
		return
	}

	access, err := h.repo.Load(r.Context(), uint(id))

	if err != nil || !access.Restricted {
		response.Error(w, 404, "administrator unavailable")
		return
	}

	response.JSON(w, 200, map[string]interface{}{
		"user_id":     id,
		"enabled":     access.Enabled,
		"permissions": access.Permissions,
	})
}

func RegisterManagementRoutes(
	r chi.Router,
	repo *SQLRepository,
	authenticate func(http.Handler) http.Handler,
) {
	handler := NewManagementHandler(repo)
	guard := RequireSuperAdministrator(repo)

	r.With(authenticate, guard).Get(
		"/admin/access/accounts", handler.List,
	)

	r.With(authenticate, guard).Post(
		"/admin/access/accounts", handler.Create,
	)

	r.With(authenticate, guard).Get(
		"/admin/access/accounts/{userID}", handler.Permissions,
	)

	r.With(authenticate, guard).Put(
		"/admin/access/accounts/{userID}", handler.Update,
	)
}
