package adminaccess

import (
	"net/http"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

const RestrictedRole = "operations_admin"

func IsSuperAdministrator(access Access) bool {
	return access.Enabled && !access.Restricted
}

func ResolveIdentity(reader Reader) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, err := identity.FromContext(r.Context())

			if err != nil || actor.UserID == 0 {
				response.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			if actor.Role != "admin" {
				next.ServeHTTP(w, r)
				return
			}

			if reader == nil {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}

			access, err := reader.Load(r.Context(), actor.UserID)

			if err != nil || !access.Enabled {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}

			if access.Restricted {
				actor.Role = RestrictedRole
			}

			next.ServeHTTP(
				w,
				r.WithContext(identity.WithUser(r.Context(), actor)),
			)
		})
	}
}

func RequireSuperAdministrator(reader Reader) func(http.Handler) http.Handler {
	return requireAccess(reader, "", true)
}

func RequirePermission(
	reader Reader,
	permission Permission,
) func(http.Handler) http.Handler {
	return requireAccess(reader, permission, false)
}

func requireAccess(
	reader Reader,
	permission Permission,
	superOnly bool,
) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			actor, err := identity.FromContext(r.Context())

			if err != nil || actor.UserID == 0 {
				response.Error(w, http.StatusUnauthorized, "unauthorized")
				return
			}

			if reader == nil ||
				(actor.Role != "admin" && actor.Role != RestrictedRole) {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}

			access, err := reader.Load(r.Context(), actor.UserID)

			if err != nil || !access.Enabled {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}

			allowed := actor.Role == "admin" &&
				IsSuperAdministrator(access)

			if !superOnly &&
				actor.Role == RestrictedRole &&
				access.Restricted &&
				access.Allows(permission) {
				allowed = true
			}

			if !allowed {
				response.Error(w, http.StatusForbidden, "forbidden")
				return
			}

			w.Header().Set("Cache-Control", "no-store")
			next.ServeHTTP(w, r)
		})
	}
}
