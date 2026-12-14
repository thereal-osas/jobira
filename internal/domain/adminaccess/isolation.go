package adminaccess

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/rodrigueghenda/jobira/internal/security/identity"
	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func IsOperationsPath(path string) bool {
	return allowedOperationsRequest(http.MethodGet, path) ||
		allowedOperationsRequest(http.MethodPost, path)
}

func allowedOperationsRequest(method, path string) bool {
	if method == http.MethodGet {
		switch path {
		case "/admin/operations/me",
			"/admin/operations/users",
			"/admin/operations/jobs",
			"/admin/operations/applications",
			"/admin/operations/bookings",
			"/admin/operations/reports",
			"/admin/operations/analytics",
			"/admin/operations/subscriptions":
			return true
		}

		return false
	}

	if method != http.MethodPost {
		return false
	}

	parts := strings.Split(path, "/")

	if len(parts) != 6 ||
		parts[0] != "" ||
		parts[1] != "admin" ||
		parts[2] != "operations" {
		return false
	}

	id, err := strconv.ParseUint(parts[4], 10, 64)

	if err != nil || id == 0 {
		return false
	}

	switch parts[3] {
	case "users":
		return parts[5] == "suspend" ||
			parts[5] == "reactivate"
	case "jobs":
		return parts[5] == "pause"
	case "applications":
		return parts[5] == "flag"
	case "reports":
		return parts[5] == "review"
	}

	return false
}

func IsolateRestrictedSession(
	next http.Handler,
) http.Handler {
	return http.HandlerFunc(func(
		w http.ResponseWriter,
		r *http.Request,
	) {
		actor, err := identity.FromContext(r.Context())

		if err != nil {
			response.Error(w, 401, "unauthorized")
			return
		}

		if actor.Role == RestrictedRole &&
			!allowedOperationsRequest(
				r.Method, r.URL.Path,
			) {
			response.Error(w, 403, "forbidden")
			return
		}

		next.ServeHTTP(w, r)
	})
}
