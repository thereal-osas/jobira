package health

import (
	"context"
	"database/sql"
	"net/http"
	"time"

	"github.com/rodrigueghenda/jobira/internal/transport/http/response"
)

// expectedMigrationVersion must match the newest file in migrations/;
// TestExpectedMigrationVersionIsLatest fails when it falls behind.
const expectedMigrationVersion = 84

type ReadinessHandler struct {
	db      *sql.DB
	timeout time.Duration
}

func NewReadinessHandler(db *sql.DB) *ReadinessHandler {
	return &ReadinessHandler{
		db:      db,
		timeout: 2 * time.Second,
	}
}

func (h *ReadinessHandler) Ready(w http.ResponseWriter, r *http.Request) {
	unavailable := func() {
		response.JSON(w, http.StatusServiceUnavailable, HealthResponse{
			Status: "unavailable",
		})
	}

	if h == nil || h.db == nil {
		unavailable()
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), h.timeout)
	defer cancel()

	if err := h.db.PingContext(ctx); err != nil {
		unavailable()
		return
	}

	var version int
	var dirty bool

	err := h.db.QueryRowContext(ctx, `
        SELECT version, dirty
        FROM public.schema_migrations
    `).Scan(&version, &dirty)

	if err != nil || dirty || version != expectedMigrationVersion {
		unavailable()
		return
	}

	response.JSON(w, http.StatusOK, HealthResponse{
		Status: "ok",
	})
}
