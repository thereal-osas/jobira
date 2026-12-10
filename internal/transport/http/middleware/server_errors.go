package middleware

import (
	"bytes"
	"encoding/json"
	"log"
	"net/http"
	"strings"
)

// GenericServerErrorMessage is what clients see for any 5xx response.
const GenericServerErrorMessage = "something went wrong on our side, please try again"

type serverErrorBody struct {
	Error     string `json:"error"`
	RequestID string `json:"request_id,omitempty"`
}

type serverErrorWriter struct {
	http.ResponseWriter
	status    int
	intercept bool
	body      bytes.Buffer
}

func (w *serverErrorWriter) WriteHeader(status int) {
	if w.status != 0 {
		return
	}

	w.status = status

	if status >= http.StatusInternalServerError {
		w.intercept = true
		return
	}

	w.ResponseWriter.WriteHeader(status)
}

func (w *serverErrorWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.WriteHeader(http.StatusOK)
	}

	if w.intercept {
		return w.body.Write(b)
	}

	return w.ResponseWriter.Write(b)
}

// HideServerErrors replaces the body of every 5xx response with a generic
// message and the request ID, and logs the original message with that ID.
// Handlers often return err.Error() with a 500, which can expose SQL or
// other internals; this keeps those details in the server log only.
func HideServerErrors(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writer := &serverErrorWriter{ResponseWriter: w}

		next.ServeHTTP(writer, r)

		if !writer.intercept {
			return
		}

		requestID, _ := r.Context().Value(RequestIDKey).(string)

		original := strings.TrimSpace(writer.body.String())

		var parsed serverErrorBody
		if json.Unmarshal(writer.body.Bytes(), &parsed) == nil && parsed.Error != "" {
			original = parsed.Error
		}

		log.Printf(
			"server error: request_id=%s %s %s %d: %s",
			requestID,
			r.Method,
			r.URL.Path,
			writer.status,
			original,
		)

		header := w.Header()
		header.Del("Content-Length")
		header.Set("Content-Type", "application/json")

		w.WriteHeader(writer.status)

		_ = json.NewEncoder(w).Encode(serverErrorBody{
			Error:     GenericServerErrorMessage,
			RequestID: requestID,
		})
	})
}
