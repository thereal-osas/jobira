package app

import (
	"net/http"
	"os"
	"strings"
)

// jobiraCORS allows the built-in Jobira origins plus JOBIRA_CORS_ORIGINS.
func jobiraCORS(next http.Handler) http.Handler {
	return corsWithOrigins(nil)(next)
}

// corsWithOrigins is the single CORS layer for the API: the built-in Jobira
// origins, JOBIRA_CORS_ORIGINS, and the origins from CORS_ALLOWED_ORIGINS.
func corsWithOrigins(configured []string) func(http.Handler) http.Handler {
	allowed := map[string]bool{
		"https://jobira.uk":             true,
		"https://www.jobira.uk":         true,
		"https://jobira-two.vercel.app": true,
	}

	extra := strings.Split(os.Getenv("JOBIRA_CORS_ORIGINS"), ",")
	extra = append(extra, configured...)

	for _, origin := range extra {
		origin = strings.TrimRight(strings.TrimSpace(origin), "/")
		if origin != "" && origin != "*" {
			allowed[origin] = true
		}
	}

	methods := map[string]bool{
		"GET":     true,
		"HEAD":    true,
		"POST":    true,
		"PUT":     true,
		"PATCH":   true,
		"DELETE":  true,
		"OPTIONS": true,
	}

	headers := map[string]bool{
		"authorization":   true,
		"content-type":    true,
		"accept":          true,
		"x-request-id":    true,
		"idempotency-key": true,
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			origin := r.Header.Get("Origin")

			w.Header().Add("Vary", "Origin")

			preflight := r.Method == http.MethodOptions &&
				r.Header.Get("Access-Control-Request-Method") != ""

			if preflight {
				w.Header().Add("Vary", "Access-Control-Request-Method")
				w.Header().Add("Vary", "Access-Control-Request-Headers")
			}

			if origin == "" {
				next.ServeHTTP(w, r)
				return
			}

			if !allowed[origin] {
				if preflight {
					http.Error(w, "origin not allowed", http.StatusForbidden)
					return
				}

				next.ServeHTTP(w, r)
				return
			}

			if preflight {
				method := r.Header.Get("Access-Control-Request-Method")

				if !methods[method] {
					http.Error(w, "method not allowed", http.StatusForbidden)
					return
				}

				for _, header := range strings.Split(
					r.Header.Get("Access-Control-Request-Headers"), ",",
				) {
					header = strings.ToLower(strings.TrimSpace(header))

					if header != "" && !headers[header] {
						http.Error(w, "header not allowed", http.StatusForbidden)
						return
					}
				}
			}

			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Expose-Headers", "X-Request-ID")

			if preflight {
				w.Header().Set(
					"Access-Control-Allow-Methods",
					"GET, HEAD, POST, PUT, PATCH, DELETE, OPTIONS",
				)

				w.Header().Set(
					"Access-Control-Allow-Headers",
					"Authorization, Content-Type, Accept, X-Request-ID, Idempotency-Key",
				)

				w.Header().Set("Access-Control-Max-Age", "600")
				w.WriteHeader(http.StatusNoContent)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
