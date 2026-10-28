package middleware

import (
	"log"
	"net/http"
	"runtime/debug"

	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

func Recover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if rec := recover(); rec != nil {
				if rec == http.ErrAbortHandler {
					panic(rec)
				}

				requestID, _ := r.Context().Value(RequestIDKey).(string)

				log.Printf(
					"panic recovered: request_id=%s %s %s: %v\n%s",
					requestID,
					r.Method,
					r.URL.Path,
					rec,
					debug.Stack(),
				)

				response.Error(
					w,
					http.StatusInternalServerError,
					"internal server error",
				)
			}
		}()

		next.ServeHTTP(w, r)
	})
}
